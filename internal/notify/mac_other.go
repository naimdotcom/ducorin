//go:build !darwin

package notify

const macSupported = false

func startMac() {}

func showOnMac(Message) error {
	return nil
}
