//go:build !darwin && !windows && !linux

package autostart

func Supported() bool { return false }
func Enabled() bool   { return false }
func Enable() error   { return nil }
func Disable() error  { return nil }
func Refresh() error  { return nil }
