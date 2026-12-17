//go:build darwin

package tray

const keepAwakeLabel = "Keep Mac awake"

func autostartUnsupportedTooltip(appName string) string {
	return "Only available when running " + appName + ".app"
}
