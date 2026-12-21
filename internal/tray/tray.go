package tray

import (
	_ "embed"
	"log"
	"strconv"
	"time"

	"fyne.io/systray"

	"ducorin/internal/autostart"
	"ducorin/internal/browser"
	"ducorin/internal/power"
	"ducorin/internal/server"
	"ducorin/internal/store"
)

//go:embed trayicon.png
var trayIcon []byte

// Tailscale gives no event when its address appears or changes, so this checks on a timer by design.
const tailscalePollInterval = 15 * time.Second

const settingKeepAwake = "keep_awake"

// Run shows the menu bar icon and blocks until the user quits.
func Run(appName string, appServer *server.Server, database *store.Store) {
	systray.Run(func() { onReady(appName, appServer, database) }, appServer.Stop)
}

// Quit ends the menu bar loop, which stops the server; it is safe to call from any goroutine.
func Quit() {
	systray.Quit()
}

func onReady(appName string, appServer *server.Server, database *store.Store) {
	systray.SetTemplateIcon(trayIcon, trayIcon)
	systray.SetTooltip(appName)

	statusItem := systray.AddMenuItem("", "")
	statusItem.Disable()
	toggleItem := systray.AddMenuItem("", "")
	openLocalItem := systray.AddMenuItem("Open on this computer", "")
	openPhoneItem := systray.AddMenuItem("Open on phone…", "")
	settingsItem := systray.AddMenuItem("Security settings…", "")
	systray.AddSeparator()
	keepAwakeItem := systray.AddMenuItemCheckbox(keepAwakeLabel, "Stops sleep while plugged in, so Ducorin and Claude keep working", false)
	if !power.Supported() {
		keepAwakeItem.Hide()
	} else if value, _, _ := database.Setting(settingKeepAwake); value == "true" {
		setKeepAwake(keepAwakeItem, database, true)
	}
	launchAtLoginItem := systray.AddMenuItemCheckbox("Launch at login", "", autostart.Enabled())
	if !autostart.Supported() {
		launchAtLoginItem.Disable()
		launchAtLoginItem.SetTooltip(autostartUnsupportedTooltip(appName))
	}
	systray.AddSeparator()
	quitItem := systray.AddMenuItem("Quit "+appName, "")

	refresh := func() {
		running := appServer.Running()
		if running {
			statusItem.SetTitle("● Running")
			toggleItem.SetTitle("Stop server")
			openLocalItem.Enable()
			settingsItem.Enable()
		} else {
			statusItem.SetTitle("○ Stopped")
			toggleItem.SetTitle("Start server")
			openLocalItem.Disable()
			settingsItem.Disable()
		}
		switch {
		case !running:
			openPhoneItem.Disable()
			openPhoneItem.SetTooltip("Start the server first")
		case appServer.PhoneURL() == "":
			openPhoneItem.Disable()
			openPhoneItem.SetTooltip(appServer.PhoneProblem())
		default:
			openPhoneItem.Enable()
			openPhoneItem.SetTooltip(appServer.PhoneURL())
		}
	}
	refresh()

	go func() {
		ticker := time.NewTicker(tailscalePollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				appServer.SyncTailscale()
				refresh()
			case <-toggleItem.ClickedCh:
				if appServer.Running() {
					appServer.Stop()
				} else if err := appServer.Start(); err != nil {
					log.Printf("start failed: %v", err)
				}
				refresh()
			case <-openLocalItem.ClickedCh:
				openURL(appServer.OneTimeURL("/"))
			case <-openPhoneItem.ClickedCh:
				// The QR page is shown on this computer; the code inside it points at the Tailscale address.
				openURL(appServer.OneTimeURL("/connect"))
			case <-settingsItem.ClickedCh:
				openURL(appServer.OneTimeURL("/settings"))
			case <-keepAwakeItem.ClickedCh:
				setKeepAwake(keepAwakeItem, database, !keepAwakeItem.Checked())
			case <-launchAtLoginItem.ClickedCh:
				toggleLaunchAtLogin(launchAtLoginItem)
			case <-quitItem.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func setKeepAwake(item *systray.MenuItem, database *store.Store, on bool) {
	if err := power.KeepAwake(on); err != nil {
		log.Printf("keep awake: %v", err)
		return
	}
	if on {
		item.Check()
	} else {
		item.Uncheck()
	}
	if err := database.SetSettings(map[string]string{settingKeepAwake: strconv.FormatBool(on)}); err != nil {
		log.Printf("save keep awake: %v", err)
	}
}

func toggleLaunchAtLogin(item *systray.MenuItem) {
	var err error
	if item.Checked() {
		err = autostart.Disable()
	} else {
		err = autostart.Enable()
	}
	if err != nil {
		log.Printf("launch at login: %v", err)
	}
	if autostart.Enabled() {
		item.Check()
	} else {
		item.Uncheck()
	}
}

func openURL(url string) {
	if err := browser.Open(url); err != nil {
		log.Printf("open %s: %v", url, err)
	}
}
