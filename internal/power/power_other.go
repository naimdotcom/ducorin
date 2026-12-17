//go:build !darwin && !windows && !linux

package power

func Supported() bool         { return false }
func KeepAwake(on bool) error { return nil }
