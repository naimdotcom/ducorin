// Package secrets keeps the authenticator secret in the safest place the system offers:
// the macOS Keychain on Macs, and (for now) Tether's own database elsewhere.
package secrets

// Store holds the one authenticator (TOTP) secret. Load returns "" when none is saved yet.
type Store interface {
	Load() (string, error)
	Save(secret string) error
}

// databaseKey is where the secret lived before the Keychain was used, and still lives on other systems.
const databaseKey = "totp_secret"
