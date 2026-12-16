package main

import (
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tether/internal/auth"
	"tether/internal/autostart"
	"tether/internal/browser"
	"tether/internal/config"
	"tether/internal/server"
	"tether/internal/tray"
	"tether/web"
)

const AppName = "Tether"

const port = 7878

func main() {
	setupLogging()

	ui, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	token, err := config.LoadOrCreateToken()
	if err != nil {
		log.Fatalf("login token: %v", err)
	}
	appServer := server.New(ui, port, auth.New(token))

	if err := appServer.Start(); err != nil {
		if anotherCopyRunning(appServer.LocalURL()) {
			log.Printf("%s is already running; opening it", AppName)
			browser.Open(appServer.LocalURL())
			return
		}
		log.Fatalf("cannot start: %v", err)
	}
	log.Printf("%s running at %s", AppName, appServer.LocalURL())

	if err := autostart.Refresh(); err != nil {
		log.Printf("launch at login refresh: %v", err)
	}

	tray.Run(AppName, appServer)
}

func anotherCopyRunning(localURL string) bool {
	client := http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(localURL + "/api/health")
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// The .app has no terminal, so logs also go to a file in the config folder.
func setupLogging() {
	configDir, err := config.Dir()
	if err != nil {
		return
	}
	logFile, err := os.OpenFile(filepath.Join(configDir, "tether.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, logFile))
}
