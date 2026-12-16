package notify

import "testing"

func TestCheckEndpoint(t *testing.T) {
	allowed := []string{
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://web.push.apple.com/abc",
		"https://wns2-par02p.notify.windows.com/w/?token=abc",
	}
	for _, endpoint := range allowed {
		if err := checkEndpoint(endpoint); err != nil {
			t.Errorf("%s refused: %v", endpoint, err)
		}
	}
	refused := []string{
		"http://fcm.googleapis.com/fcm/send/abc",
		"https://fcm.googleapis.com:8443/x",
		"https://evilfcm.googleapis.com.attacker.net/x",
		"https://notfcm.googleapis.com.evil/x",
		"https://192.168.1.1/x",
		"https://user@fcm.googleapis.com/x",
		"file:///etc/passwd",
		"",
	}
	for _, endpoint := range refused {
		if checkEndpoint(endpoint) == nil {
			t.Errorf("%s accepted", endpoint)
		}
	}
}
