package store

import "time"

type ChatRunSettings struct {
	ProjectID string
	SessionID string
	Model     string
	Mode      string
	Effort    string
	UpdatedAt time.Time
}

func (store *Store) SetChatRunSettings(projectID, sessionID, model, mode, effort string, now time.Time) error {
	_, err := store.db.Exec(
		`INSERT INTO chat_run_settings (project_id, session_id, model, mode, effort, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_id, session_id) DO UPDATE SET
			model = excluded.model,
			mode = excluded.mode,
			effort = excluded.effort,
			updated_at = excluded.updated_at`,
		projectID, sessionID, model, mode, effort, now.Unix(),
	)
	return err
}

// AllChatRunSettings returns all persisted per-chat run settings.
func (store *Store) AllChatRunSettings() ([]ChatRunSettings, error) {
	rows, err := store.db.Query(
		`SELECT project_id, session_id, model, mode, effort, updated_at FROM chat_run_settings`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []ChatRunSettings{}
	for rows.Next() {
		var entry ChatRunSettings
		var updatedAt int64
		if err := rows.Scan(&entry.ProjectID, &entry.SessionID, &entry.Model, &entry.Mode, &entry.Effort, &updatedAt); err != nil {
			return nil, err
		}
		entry.UpdatedAt = time.Unix(updatedAt, 0)
		result = append(result, entry)
	}
	return result, rows.Err()
}
