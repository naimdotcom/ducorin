//go:build !darwin

package autostart

// shortcut: launch at login is macOS-only for now; Windows comes with the Windows build.

func Supported() bool { return false }
func Enabled() bool   { return false }
func Enable() error   { return nil }
func Disable() error  { return nil }
func Refresh() error  { return nil }
