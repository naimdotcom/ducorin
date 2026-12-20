package main

import (
	"fmt"
	"os"
	"strings"

	"tether/internal/agent"
)

func runAddonCommand(args []string) int {
	if len(args) != 2 || args[0] != "check" || args[1] == "" {
		fmt.Fprintln(os.Stderr, "usage: tether addon check <file>")
		return 2
	}
	data, err := os.ReadFile(args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	manifest, err := agent.Parse(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("OK: %s (%s), protocol %s\n", manifest.Name, manifest.ID, manifest.Protocol)
	if unavailable := manifest.UnavailableFeatures(); len(unavailable) > 0 {
		fmt.Printf("Not available in Tether yet: %s\n", strings.Join(unavailable, ", "))
	}
	return 0
}
