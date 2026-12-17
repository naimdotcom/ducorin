package speech

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestInstallAndOpenGood(t *testing.T) {
	payloads := map[string][]byte{
		"cactus.js":    []byte("function createCactus() { return {}; }"),
		"cactus.wasm":  []byte("wasm-bytes"),
		"whistle.cact": []byte("model-bytes-here"),
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect-cactus.js":
			http.Redirect(w, r, "/cactus.js", http.StatusFound)
		case "/cactus.js":
			w.Write(payloads["cactus.js"])
		case "/cactus.wasm":
			w.Write(payloads["cactus.wasm"])
		case "/whistle.cact":
			w.Write(payloads["whistle.cact"])
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	files := []FileSpec{
		{
			Name:        "cactus.js",
			URL:         srv.URL + "/redirect-cactus.js",
			Size:        int64(len(payloads["cactus.js"])),
			SHA256:      sha256Hex(payloads["cactus.js"]),
			ContentType: "text/javascript",
		},
		{
			Name:        "cactus.wasm",
			URL:         srv.URL + "/cactus.wasm",
			Size:        int64(len(payloads["cactus.wasm"])),
			SHA256:      sha256Hex(payloads["cactus.wasm"]),
			ContentType: "application/wasm",
		},
		{
			Name:        "whistle.cact",
			URL:         srv.URL + "/whistle.cact",
			Size:        int64(len(payloads["whistle.cact"])),
			SHA256:      sha256Hex(payloads["whistle.cact"]),
			ContentType: "application/octet-stream",
		},
	}

	mgr := NewWithConfig(t.TempDir(), "test-v1", files, srv.Client())
	initial := mgr.Status()
	if initial.Installed {
		t.Fatalf("expected initial Installed=false")
	}
	if initial.Version != "test-v1" {
		t.Fatalf("expected version test-v1, got %q", initial.Version)
	}

	status, err := mgr.Install(context.Background())
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if !status.Installed {
		t.Fatalf("expected Installed=true after Install")
	}
	wantSize := int64(len(payloads["cactus.js"]) + len(payloads["cactus.wasm"]) + len(payloads["whistle.cact"]))
	if status.SizeBytes != wantSize {
		t.Fatalf("SizeBytes = %d, want %d", status.SizeBytes, wantSize)
	}

	for _, want := range files {
		spec, file, _, ok := mgr.OpenFile("test-v1", want.Name)
		if !ok {
			t.Fatalf("OpenFile(%q) returned ok=false", want.Name)
		}
		file.Close()
		if spec.ContentType != want.ContentType {
			t.Fatalf("ContentType(%q) = %q, want %q", want.Name, spec.ContentType, want.ContentType)
		}
	}

	if _, _, _, ok := mgr.OpenFile("test-v1", "unknown.txt"); ok {
		t.Fatalf("expected OpenFile for unknown name to fail")
	}
	if _, _, _, ok := mgr.OpenFile("other-v1", "cactus.js"); ok {
		t.Fatalf("expected OpenFile for wrong version to fail")
	}
}

func TestInstallRejectsWrongHashAndLeavesNothingOnDisk(t *testing.T) {
	body := []byte("bad-payload")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer srv.Close()

	root := t.TempDir()
	files := []FileSpec{
		{
			Name:        "cactus.js",
			URL:         srv.URL + "/cactus.js",
			Size:        int64(len(body)),
			SHA256:      "0000000000000000000000000000000000000000000000000000000000000000",
			ContentType: "text/javascript",
		},
	}

	mgr := NewWithConfig(root, "test-v1", files, srv.Client())
	if _, err := mgr.Install(context.Background()); err == nil {
		t.Fatalf("expected Install to fail on wrong hash")
	}
	if mgr.Status().Installed {
		t.Fatalf("expected Installed=false after failed hash check")
	}

	entries, err := os.ReadDir(filepath.Join(root, "test-v1"))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no files left on disk, found %d", len(entries))
	}
}

func TestInstallRejectsWrongSizeAndLeavesNothingOnDisk(t *testing.T) {
	body := []byte("too-short")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer srv.Close()

	root := t.TempDir()
	files := []FileSpec{
		{
			Name:        "cactus.js",
			URL:         srv.URL + "/cactus.js",
			Size:        100,
			SHA256:      sha256Hex(body),
			ContentType: "text/javascript",
		},
	}

	mgr := NewWithConfig(root, "test-v1", files, srv.Client())
	if _, err := mgr.Install(context.Background()); err == nil {
		t.Fatalf("expected Install to fail on wrong size")
	}
	entries, err := os.ReadDir(filepath.Join(root, "test-v1"))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected no files left on disk, found %d", len(entries))
	}
}

func TestCorruptFileOnDiskIsRemovedAndNotServed(t *testing.T) {
	body := []byte("valid-data")
	root := t.TempDir()
	files := []FileSpec{
		{
			Name:        "cactus.js",
			URL:         "http://127.0.0.1:0/unused",
			Size:        int64(len(body)),
			SHA256:      sha256Hex(body),
			ContentType: "text/javascript",
		},
	}
	mgr := NewWithConfig(root, "test-v1", files, nil)

	versionDir := filepath.Join(root, "test-v1")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	corruptPath := filepath.Join(versionDir, "cactus.js")
	if err := os.WriteFile(corruptPath, []byte("corruptdat"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, _, ok := mgr.OpenFile("test-v1", "cactus.js"); ok {
		t.Fatalf("expected corrupt file not to be served")
	}
	if _, err := os.Stat(corruptPath); !os.IsNotExist(err) {
		t.Fatalf("expected corrupt file to be removed, stat err = %v", err)
	}
}
