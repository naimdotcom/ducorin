package secrets

import (
	"errors"
	"log"

	"github.com/keybase/go-keychain"

	"tether/internal/store"
)

const (
	keychainService = "Tether"
	keychainAccount = "authenticator"
	keychainLabel   = "Tether authenticator secret"
)

type keychainStore struct{}

// New returns the Keychain store, first moving a secret left in the database by older versions.
func New(database *store.Store) (Store, error) {
	keychainSecrets := keychainStore{}
	legacy, found, err := database.Setting(databaseKey)
	if err != nil || !found {
		return keychainSecrets, err
	}
	existing, err := keychainSecrets.Load()
	if err != nil {
		return nil, err
	}
	if existing == "" {
		if err := keychainSecrets.Save(legacy); err != nil {
			return nil, err
		}
	}
	if err := database.DeleteSetting(databaseKey); err != nil {
		return nil, err
	}
	log.Printf("moved the authenticator secret into the Keychain")
	return keychainSecrets, nil
}

func (keychainStore) Load() (string, error) {
	data, err := keychain.GetGenericPassword(keychainService, keychainAccount, "", "")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// Save replaces the item instead of updating it, so its access list is created fresh for this app.
// It stays on this Mac: no iCloud Keychain sync.
func (keychainStore) Save(secret string) error {
	err := keychain.DeleteGenericPasswordItem(keychainService, keychainAccount)
	if err != nil && !errors.Is(err, keychain.ErrorItemNotFound) {
		return err
	}
	item := keychain.NewGenericPassword(keychainService, keychainAccount, keychainLabel, []byte(secret), "")
	item.SetSynchronizable(keychain.SynchronizableNo)
	item.SetAccessible(keychain.AccessibleAfterFirstUnlockThisDeviceOnly)
	return keychain.AddItem(item)
}
