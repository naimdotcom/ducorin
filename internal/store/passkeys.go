package store

import "time"

// Passkey is a public key a phone or computer registered for signing in with Face ID, a fingerprint
// or a device PIN. Credential is the library's JSON for it; no private key is ever stored.
type Passkey struct {
	ID           int64     `json:"id"`
	CredentialID string    `json:"-"`
	Credential   string    `json:"-"`
	Name         string    `json:"name"`
	CreatedAt    time.Time `json:"createdAt"`
	LastUsedAt   time.Time `json:"lastUsedAt,omitzero"`
}

func (store *Store) Passkeys() ([]Passkey, error) {
	rows, err := store.db.Query(`SELECT id, credential_id, credential, name, created_at, last_used_at FROM passkeys ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	passkeys := []Passkey{}
	for rows.Next() {
		var passkey Passkey
		var createdAt, lastUsedAt int64
		if err := rows.Scan(&passkey.ID, &passkey.CredentialID, &passkey.Credential, &passkey.Name, &createdAt, &lastUsedAt); err != nil {
			return nil, err
		}
		passkey.CreatedAt = time.Unix(createdAt, 0)
		if lastUsedAt > 0 {
			passkey.LastUsedAt = time.Unix(lastUsedAt, 0)
		}
		passkeys = append(passkeys, passkey)
	}
	return passkeys, rows.Err()
}

func (store *Store) AddPasskey(passkey Passkey) error {
	_, err := store.db.Exec(`INSERT INTO passkeys (credential_id, credential, name, created_at) VALUES (?, ?, ?, ?)`,
		passkey.CredentialID, passkey.Credential, passkey.Name, passkey.CreatedAt.Unix())
	return err
}

// UsePasskey saves the credential after a sign-in (its counter changes) and when it was used.
func (store *Store) UsePasskey(credentialID, credential string, at time.Time) error {
	_, err := store.db.Exec(`UPDATE passkeys SET credential = ?, last_used_at = ? WHERE credential_id = ?`,
		credential, at.Unix(), credentialID)
	return err
}

func (store *Store) DeletePasskey(id int64) error {
	_, err := store.db.Exec(`DELETE FROM passkeys WHERE id = ?`, id)
	return err
}
