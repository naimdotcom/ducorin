package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	settings, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if settings.Port != DefaultPort {
		t.Fatalf("Port = %d, want %d", settings.Port, DefaultPort)
	}
	if len(settings.AllowedRoots) != 1 {
		t.Fatalf("AllowedRoots = %v, want 1 default", settings.AllowedRoots)
	}
	if len(settings.HiddenFolders) != 0 {
		t.Fatalf("HiddenFolders = %v, want empty", settings.HiddenFolders)
	}
}

func TestLoadPortValidation(t *testing.T) {
	for _, bad := range []string{`{"port": 0}`, `{"port": -1}`, `{"port": 65536}`} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Fatalf("expected error for %s", bad)
		}
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"port": 9090}`), 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Port != 9090 {
		t.Fatalf("Port = %d, want 9090", settings.Port)
	}
}

func TestLoadHiddenFolders(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	raw := `{"hiddenFolders": ["~/Developer/secret/", "/tmp/a/../b", "node_modules", "  "]}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(home, "Developer", "secret"),
		filepath.Clean("/tmp/b"),
		"node_modules",
	}
	if len(settings.HiddenFolders) != len(want) {
		t.Fatalf("HiddenFolders = %v, want %v", settings.HiddenFolders, want)
	}
	for i := range want {
		if settings.HiddenFolders[i] != want[i] {
			t.Errorf("HiddenFolders[%d] = %q, want %q", i, settings.HiddenFolders[i], want[i])
		}
	}
}
