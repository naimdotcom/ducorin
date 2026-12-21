package store

import (
	"time"

	"ducorin/internal/agent"
)

type AgentRecord = agent.Record

func (store *Store) AgentRecords() ([]AgentRecord, error) {
	rows, err := store.db.Query(
		`SELECT id, manifest, enabled, removed, added_at FROM agents ORDER BY added_at ASC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := []AgentRecord{}
	for rows.Next() {
		var record AgentRecord
		var enabled, removed int
		var addedAt int64
		if err := rows.Scan(&record.ID, &record.Manifest, &enabled, &removed, &addedAt); err != nil {
			return nil, err
		}
		record.Enabled = enabled != 0
		record.Removed = removed != 0
		record.AddedAt = time.Unix(addedAt, 0)
		records = append(records, record)
	}
	return records, rows.Err()
}

func (store *Store) SaveAgentRecord(record AgentRecord) error {
	_, err := store.db.Exec(
		`INSERT INTO agents (id, manifest, enabled, removed, added_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
			manifest = excluded.manifest,
			enabled = excluded.enabled,
			removed = excluded.removed,
			added_at = excluded.added_at`,
		record.ID,
		record.Manifest,
		boolToInt(record.Enabled),
		boolToInt(record.Removed),
		record.AddedAt.Unix(),
	)
	return err
}

func (store *Store) DeleteAgentRecord(id string) error {
	_, err := store.db.Exec("DELETE FROM agents WHERE id = ?", id)
	return err
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
