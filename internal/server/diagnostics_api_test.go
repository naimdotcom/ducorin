package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ducorin/internal/network"
	"ducorin/internal/notify"
	"ducorin/internal/sessions"
	"ducorin/internal/store"
)

func TestRedactLogLine(t *testing.T) {
	cases := []struct {
		name  string
		input string
		hide  string
		keep  string
	}{
		{
			name:  "one-time login token",
			input: "opening http://127.0.0.1:7878/api/auth/local?token=supersecretonetime123&next=%2Fsetup",
			hide:  "supersecretonetime123",
			keep:  "/api/auth/local?token=[REDACTED]&next=%2Fsetup",
		},
		{
			name:  "bearer token",
			input: "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.abcdef123456.sig1234567890",
			hide:  "abcdef123456",
			keep:  "Authorization: Bearer [REDACTED]",
		},
		{
			name:  "anthropic key",
			input: "failed with sk-ant-api03-verysecretkey1234567890",
			hide:  "verysecretkey",
			keep:  "failed with [REDACTED]",
		},
		{
			name:  "email address",
			input: "user alice.smith+test@example.com signed in",
			hide:  "alice.smith+test@example.com",
			keep:  "user [REDACTED_EMAIL] signed in",
		},
		{
			name:  "long hex secret",
			input: "hash=0123456789abcdef0123456789abcdef01234567",
			hide:  "0123456789abcdef0123456789abcdef01234567",
			keep:  "[REDACTED]",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := redactLogLine(tc.input)
			if strings.Contains(got, tc.hide) {
				t.Fatalf("secret %q still present in %q", tc.hide, got)
			}
			if !strings.Contains(got, tc.keep) {
				t.Fatalf("got %q, expected to contain %q", got, tc.keep)
			}
		})
	}
}

func TestReadLogTail(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "ducorin.log")
	var builder strings.Builder
	for i := 1; i <= 150; i++ {
		builder.WriteString("line ")
		builder.WriteString(strings.Repeat("x", 10))
		builder.WriteByte('\n')
	}
	if err := os.WriteFile(logPath, []byte(builder.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := readLogTail(logPath, 100)
	if len(lines) != 100 {
		t.Fatalf("len(readLogTail) = %d, want 100", len(lines))
	}
}

func TestHandleDiagnostics(t *testing.T) {
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	notifier, err := notify.New(database, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "ducorin.log")
	if err := os.WriteFile(logPath, []byte("2026/12/16 login http://127.0.0.1:7878/api/auth/local?token=secret123&next=%2F\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	api := &diagnosticsAPI{
		notifier:           notifier,
		certificates:       network.NewCertificates(dir),
		claudeSettingsPath: filepath.Join(dir, "missing-settings.json"),
		hookURL:            "http://127.0.0.1:7878/api/hook",
		logPath:            logPath,
		tailscaleIP:        func() string { return "" },
	}

	request := httptest.NewRequest(http.MethodGet, "/api/diagnostics", nil)
	recorder := httptest.NewRecorder()
	api.handleDiagnostics(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	var report DiagnosticsReport
	if err := json.Unmarshal(recorder.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Checks) != 8 {
		t.Fatalf("len(Checks) = %d, want 8", len(report.Checks))
	}
	if len(report.LogTail) != 1 || strings.Contains(report.LogTail[0], "secret123") {
		t.Fatalf("unexpected log tail: %v", report.LogTail)
	}
}

func TestHandleMuteProject(t *testing.T) {
	dir := t.TempDir()
	database, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	notifier, err := notify.New(database, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	projectsRoot := filepath.Join(dir, "projects")
	projectDir := filepath.Join(projectsRoot, "my-project")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}

	line := `{"type":"user","cwd":"/work/app","message":{"role":"user","content":"hi"}}` + "\n"
	if err := os.WriteFile(filepath.Join(projectDir, "abc.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	api := &sessionsAPI{
		library:  sessions.NewLibrary(projectsRoot),
		notifier: notifier,
	}

	mux := http.NewServeMux()
	api.register(mux)

	req := httptest.NewRequest(http.MethodPut, "/api/projects/my-project/mute", strings.NewReader(`{"muted":true}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mute status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !notifier.IsProjectMuted("my-project") {
		t.Fatal("expected project to be muted")
	}

	projectsReq := httptest.NewRequest(http.MethodGet, "/api/projects", nil)
	projectsRec := httptest.NewRecorder()
	mux.ServeHTTP(projectsRec, projectsReq)
	if projectsRec.Code != http.StatusOK {
		t.Fatalf("projects status = %d", projectsRec.Code)
	}
	var projects []projectResponse
	if err := json.Unmarshal(projectsRec.Body.Bytes(), &projects); err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || !projects[0].Muted {
		t.Fatalf("projects = %+v, want 1 muted project", projects)
	}
}
