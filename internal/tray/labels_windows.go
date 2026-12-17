//go:build windows

package tray

const keepAwakeLabel = "Keep PC awake"

func autostartUnsupportedTooltip(string) string {
	return "Not available when running from a temporary build"
}
