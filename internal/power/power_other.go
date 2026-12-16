//go:build !darwin

package power

// shortcut: keep-awake is macOS-only for now; Windows comes with the Windows build.

func Supported() bool         { return false }
func KeepAwake(on bool) error { return nil }
