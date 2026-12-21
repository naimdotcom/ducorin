//go:build linux

package notify

import "os/exec"

const macSupported = true

func startMac() {}

func showOnMac(message Message) error {
	args := []string{"--app-name=Ducorin"}
	if message.Tag != "" {
		args = append(args, "--hint=string:x-canonical-private-synchronous:"+message.Tag)
	}
	args = append(args, "--", message.Title, message.Body)
	return exec.Command("notify-send", args...).Run()
}
