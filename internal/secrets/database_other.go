//go:build !darwin

package secrets

import "tether/internal/store"

// shortcut: other systems keep the secret in the database until the Windows step adds Credential Manager.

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
