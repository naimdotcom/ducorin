package tray

import (
	_ "embed"
	"log"
	"time"

	"fyne.io/systray"

	"tether/internal/autostart"
	"tether/internal/browser"
	"tether/internal/server"
)

//go:embed trayicon.png
var trayIcon []byte

const tailscalePollInterval = 15 * time.Second

// Run shows the menu bar icon and blocks until the user quits.
func Run(appName string, appServer *server.Server) {
	systray.Run(func() { onReady(appName, appServer) }, appServer.Stop)
}

func onReady(appName string, appServer *server.Server) {
	systray.SetTemplateIcon(trayIcon, trayIcon)
	systray.SetTooltip(appName)

	statusItem := systray.AddMenuItem("", "")
	statusItem.Disable()
	toggleItem := systray.AddMenuItem("", "")
	openLocalItem := systray.AddMenuItem("Open on this computer", "")
	openPhoneItem := systray.AddMenuItem("Open on phone…", "")
	settingsItem := systray.AddMenuItem("Security settings…", "")
	systray.AddSeparator()
	launchAtLoginItem := systray.AddMenuItemCheckbox("Launch at login", "", autostart.Enabled())
	if !autostart.Supported() {
		launchAtLoginItem.Disable()
		launchAtLoginItem.SetTooltip("Only available when running " + appName + ".app")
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
			openPhoneItem.SetTooltip("Tailscale is not connected on this computer")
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
				openURL(appServer.LocalURL())
			case <-openPhoneItem.ClickedCh:
				// The QR page is shown on this computer; the code inside it points at the Tailscale address.
				openURL(appServer.LocalURL() + "/connect")
			case <-settingsItem.ClickedCh:
				openURL(appServer.LocalURL() + "/settings")
			case <-launchAtLoginItem.ClickedCh:
				toggleLaunchAtLogin(launchAtLoginItem)
			case <-quitItem.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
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
