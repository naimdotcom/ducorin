package notify

import "os/exec"

const macSupported = true

// Built-in macOS sounds: a clear chime when Claude is waiting for you, a softer one when it finished.
var macSounds = map[Kind]string{
	KindAttention: "Glass",
	KindFinished:  "Hero",
	KindTest:      "Glass",
}

// The text goes in as arguments, never into the script itself, so a message cannot inject AppleScript.
const macNotificationScript = `on run argv
display notification (item 2 of argv) with title (item 1 of argv) sound name (item 3 of argv)
end run`

func showOnMac(message Message) error {
	return exec.Command("/usr/bin/osascript", "-e", macNotificationScript, message.Title, message.Body, macSounds[message.Kind]).Run()
}
