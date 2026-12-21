package notify

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework UserNotifications
#include <stdbool.h>
#include <stdlib.h>

bool ducorinMacNotificationsAvailable(void);
void ducorinMacNotificationsStart(void);
void ducorinMacNotify(const char *identifier, const char *title, const char *body, const char *permissionID, const char *path);
*/
import "C"

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"os/exec"
	"strings"
	"sync"
	"unsafe"
)

const macSupported = true

// Native notifications need the app's identity, which only the Ducorin.app bundle has; a bare
// ./bin/ducorin (make run) shows them through AppleScript instead.
var (
	macNative     = bool(C.ducorinMacNotificationsAvailable())
	macNativeOnce sync.Once
)

// startMac asks macOS for permission once, as Ducorin, and starts listening for clicks.
func startMac() {
	if macNative {
		macNativeOnce.Do(func() { C.ducorinMacNotificationsStart() })
	}
}

func showOnMac(message Message) error {
	if !macNative {
		return showWithAppleScript(message)
	}
	identifier := message.Tag
	if identifier == "" {
		identifier = randomIdentifier()
	}
	values := []*C.char{}
	cString := func(value string) *C.char {
		pointer := C.CString(strings.ToValidUTF8(value, "�"))
		values = append(values, pointer)
		return pointer
	}
	C.ducorinMacNotify(cString(identifier), cString(message.Title), cString(message.Body), cString(message.PermissionID), cString(message.URL))
	for _, pointer := range values {
		C.free(unsafe.Pointer(pointer))
	}
	return nil
}

//export ducorinMacNotificationAction
func ducorinMacNotificationAction(action, permissionID, path *C.char) {
	// Off the main thread, so a slow answer never stalls the menu bar.
	go handleMacAction(C.GoString(action), C.GoString(permissionID), C.GoString(path))
}

//export ducorinMacNotificationError
func ducorinMacNotificationError(message *C.char) {
	log.Printf("mac notification: %s", C.GoString(message))
}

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

func showWithAppleScript(message Message) error {
	return exec.Command("/usr/bin/osascript", "-e", macNotificationScript, message.Title, message.Body, macSounds[message.Kind]).Run()
}

func randomIdentifier() string {
	bytes := make([]byte, 8)
	rand.Read(bytes)
	return hex.EncodeToString(bytes)
}
