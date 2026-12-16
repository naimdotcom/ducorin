//go:build !darwin

package notify

const macSupported = false

func showOnMac(Message) error {
	return nil
}
