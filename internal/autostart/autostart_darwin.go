package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Must match CFBundleIdentifier in packaging/macos/Info.plist.
const label = "io.github.naimdotcom.ducorin"

const plistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`

func plistPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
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

// Supported reports whether launch at login can be used: only from inside the .app,
// so a `go run` temp binary never gets registered.
func Supported() bool {
	return strings.Contains(executablePath(), ".app/Contents/MacOS/")
}

func Enabled() bool {
	_, err := os.Stat(plistPath())
	return err == nil
}

func Enable() error {
	path := plistPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf(plistTemplate, label, xmlEscape(executablePath()))
	return os.WriteFile(path, []byte(content), 0o644)
}

func Disable() error {
	err := os.Remove(plistPath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Refresh rewrites an enabled entry so it follows the app if it was moved.
func Refresh() error {
	if Supported() && Enabled() {
		return Enable()
	}
	return nil
}

func xmlEscape(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}
