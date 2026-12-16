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
	"tether/internal/secrets"
	"tether/internal/server"
	"tether/internal/sessions"
	"tether/internal/store"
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
	configDir, err := config.Dir()
	if err != nil {
		log.Fatalf("config folder: %v", err)
	}
	database, err := store.Open(filepath.Join(configDir, "tether.db"))
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close()
	secretStore, err := secrets.New(database)
	if err != nil {
		log.Fatalf("secret store: %v", err)
	}
	authenticator, err := auth.New(database, secretStore)
	if err != nil {
		log.Fatalf("read authenticator secret: %v", err)
	}

	sessionsRoot, err := sessions.DefaultRoot()
	if err != nil {
		log.Fatalf("sessions folder: %v", err)
	}
	watcher, err := sessions.Watch(sessionsRoot)
	if err != nil {
		log.Fatalf("watch sessions: %v", err)
	}
	appServer := server.New(ui, port, authenticator, sessions.NewLibrary(sessionsRoot), watcher)

	if err := appServer.Start(); err != nil {
		if anotherCopyRunning(appServer.LocalURL()) {
			log.Printf("%s is already running; opening it", AppName)
			browser.Open(appServer.LocalURL())
			return
		}
		log.Fatalf("cannot start: %v", err)
	}
	log.Printf("%s running at %s", AppName, appServer.LocalURL())

	if !authenticator.SetupComplete() {
		browser.Open(appServer.LocalURL() + "/setup")
	}

	if err := autostart.Refresh(); err != nil {
		log.Printf("launch at login refresh: %v", err)
	}

	tray.Run(AppName, appServer, database)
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
