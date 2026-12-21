// Package secrets keeps the authenticator secret in Ducorin's own 0600 database inside the 0700 data folder.
package secrets

import "ducorin/internal/store"

// Store holds the one authenticator (TOTP) secret. Load returns "" when none is saved yet.
type Store interface {
	Load() (string, error)
	Save(secret string) error
}

const databaseKey = "totp_secret"

type databaseStore struct {
	database *store.Store
}

func New(database *store.Store) (Store, error) {
	return databaseStore{database: database}, nil
}

func (secrets databaseStore) Load() (string, error) {
	value, _, err := secrets.database.Setting(databaseKey)
	return value, err
}

func (secrets databaseStore) Save(secret string) error {
	return secrets.database.SetSettings(map[string]string{databaseKey: secret})
}
