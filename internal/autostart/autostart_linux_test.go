//go:build linux

package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopExecEscape(t *testing.T) {
	got := desktopExecEscape(`/opt/My App/$bin/ducorin%1`)
	want := `"/opt/My App/\$bin/ducorin%%1"`
	if got != want {
		t.Errorf("desktopExecEscape = %q, want %q", got, want)
	}
}

func TestLinuxAutostartLifecycle(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	if Enabled() {
		t.Fatal("Enabled() = true before Enable()")
	}
	if err := Enable(); err != nil {
		t.Fatalf("Enable() error = %v", err)
	}
	if !Enabled() {
		t.Fatal("Enabled() = false after Enable()")
	}

	desktopFile := filepath.Join(configHome, "autostart", "ducorin.desktop")
	content, err := os.ReadFile(desktopFile)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", desktopFile, err)
	}
	if !strings.Contains(string(content), "Type=Application") || !strings.Contains(string(content), "Exec=") {
		t.Errorf("unexpected desktop entry:\n%s", content)
	}

	if err := Disable(); err != nil {
		t.Fatalf("Disable() error = %v", err)
	}
	if Enabled() {
		t.Fatal("Enabled() = true after Disable()")
	}
	if err := Disable(); err != nil {
		t.Fatalf("second Disable() error = %v", err)
	}
}
