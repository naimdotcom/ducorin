//go:build windows

package notify

import (
	"os"
	"os/exec"
	"syscall"
)

const macSupported = true

func startMac() {}

// The title and body are passed via environment variables so arbitrary text cannot inject PowerShell.
const windowsToastScript = `
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$template = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$textNodes = $template.GetElementsByTagName("text")
$textNodes.Item(0).AppendChild($template.CreateTextNode($env:DUCORIN_NOTIFY_TITLE)) | Out-Null
$textNodes.Item(1).AppendChild($template.CreateTextNode($env:DUCORIN_NOTIFY_BODY)) | Out-Null
$toast = [Windows.UI.Notifications.ToastNotification]::new($template)
$appId = "{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe"
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier($appId).Show($toast)
`

func showOnMac(message Message) error {
	command := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", windowsToastScript)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	command.Env = append(os.Environ(),
		"DUCORIN_NOTIFY_TITLE="+message.Title,
		"DUCORIN_NOTIFY_BODY="+message.Body,
	)
	return command.Run()
}
