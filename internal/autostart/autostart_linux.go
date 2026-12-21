//go:build linux

package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const desktopTemplate = `[Desktop Entry]
Type=Application
Name=Ducorin
Comment=Remote control for Claude Code
Exec=%s
Terminal=false
X-GNOME-Autostart-enabled=true
`

func desktopPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", "ducorin.desktop"), nil
}

func executablePath() string {
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		return resolved
	}
	return executable
}

func Supported() bool {
	exe := executablePath()
	return exe != "" && !strings.Contains(exe, "go-build")
}

func Enabled() bool {
	path, err := desktopPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func Enable() error {
	exe := executablePath()
	if exe == "" {
		return errors.New("cannot determine executable path")
	}
	path, err := desktopPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(desktopTemplate, desktopExecEscape(exe))
	return os.WriteFile(path, []byte(content), 0o644)
}

func Disable() error {
	path, err := desktopPath()
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Refresh rewrites an enabled entry so it follows the binary if it was moved.
func Refresh() error {
	if Supported() && Enabled() {
		return Enable()
	}
	return nil
}

func desktopExecEscape(path string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`", `%`, `%%`).Replace(path)
	return `"` + escaped + `"`
}
