package main

import (
	"io/fs"
	"log"
	"net/http"

	"tether/internal/server"
	"tether/web"
)

const AppName = "Tether"

// Localhost only for now; Tailscale binding comes with the network step.
const listenAddress = "127.0.0.1:7878"

func main() {
	ui, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s running at http://%s", AppName, listenAddress)
	log.Fatal(http.ListenAndServe(listenAddress, server.New(ui)))
}
