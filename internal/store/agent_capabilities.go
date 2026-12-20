package store

import (
	"database/sql"
	"errors"
	"time"
)

// AgentCapabilities returns the saved JSON of what an agent offered in a folder, and when it was asked.
func (store *Store) AgentCapabilities(agentID, folder string) ([]byte, time.Time, bool, error) {
	var encoded string
	var fetchedAt int64
	err := store.db.QueryRow(
		`SELECT capabilities, fetched_at FROM agent_capabilities WHERE agent_id = ? AND folder = ?`,
		agentID, folder,
	).Scan(&encoded, &fetchedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, time.Time{}, false, nil
	}
	if err != nil {
		return nil, time.Time{}, false, err
	}
	return []byte(encoded), time.Unix(fetchedAt, 0), true, nil
}

func (store *Store) SaveAgentCapabilities(agentID, folder string, encoded []byte, fetchedAt time.Time) error {
	_, err := store.db.Exec(
		`INSERT INTO agent_capabilities (agent_id, folder, capabilities, fetched_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(agent_id, folder) DO UPDATE SET
			capabilities = excluded.capabilities,
			fetched_at = excluded.fetched_at`,
		agentID, folder, string(encoded), fetchedAt.Unix(),
	)
	return err
}
