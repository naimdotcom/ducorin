//go:build !darwin && !windows

package tray

const keepAwakeLabel = "Keep computer awake"

func autostartUnsupportedTooltip(string) string {
	return "Not available when running from a temporary build"
}
