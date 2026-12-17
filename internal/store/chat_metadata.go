package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

type ChatMetadata struct {
	ProjectID string
	SessionID string
	Title     string
	Pinned    bool
	Archived  bool
	UpdatedAt time.Time
}

type ChatMetadataUpdate struct {
	Title    *string
	Pinned   *bool
	Archived *bool
}

func (store *Store) GetChatMetadata(projectID, sessionID string) (ChatMetadata, error) {
	meta := ChatMetadata{ProjectID: projectID, SessionID: sessionID}
	var pinned, archived int
	var updatedAt int64
	err := store.db.QueryRow(
		`SELECT title, pinned, archived, updated_at FROM chat_metadata WHERE project_id = ? AND session_id = ?`,
		projectID, sessionID,
	).Scan(&meta.Title, &pinned, &archived, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return meta, nil
	}
	if err != nil {
		return ChatMetadata{}, err
	}
	meta.Pinned = pinned != 0
	meta.Archived = archived != 0
	meta.UpdatedAt = time.Unix(updatedAt, 0)
	return meta, nil
}

func (store *Store) ProjectChatMetadata(projectID string) (map[string]ChatMetadata, error) {
	rows, err := store.db.Query(
		`SELECT session_id, title, pinned, archived, updated_at FROM chat_metadata WHERE project_id = ?`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]ChatMetadata{}
	for rows.Next() {
		meta := ChatMetadata{ProjectID: projectID}
		var pinned, archived int
		var updatedAt int64
		if err := rows.Scan(&meta.SessionID, &meta.Title, &pinned, &archived, &updatedAt); err != nil {
			return nil, err
		}
		meta.Pinned = pinned != 0
		meta.Archived = archived != 0
		meta.UpdatedAt = time.Unix(updatedAt, 0)
		result[meta.SessionID] = meta
	}
	return result, rows.Err()
}

// AllChatMetadata returns all stored chat metadata keyed by "projectID/sessionID".
func (store *Store) AllChatMetadata() (map[string]ChatMetadata, error) {
	rows, err := store.db.Query(
		`SELECT project_id, session_id, title, pinned, archived, updated_at FROM chat_metadata`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]ChatMetadata{}
	for rows.Next() {
		var meta ChatMetadata
		var pinned, archived int
		var updatedAt int64
		if err := rows.Scan(&meta.ProjectID, &meta.SessionID, &meta.Title, &pinned, &archived, &updatedAt); err != nil {
			return nil, err
		}
		meta.Pinned = pinned != 0
		meta.Archived = archived != 0
		meta.UpdatedAt = time.Unix(updatedAt, 0)
		result[meta.ProjectID+"/"+meta.SessionID] = meta
	}
	return result, rows.Err()
}

func (store *Store) UpdateChatMetadata(projectID, sessionID string, update ChatMetadataUpdate, now time.Time) (ChatMetadata, error) {
	transaction, err := store.db.Begin()
	if err != nil {
		return ChatMetadata{}, err
	}

	meta := ChatMetadata{ProjectID: projectID, SessionID: sessionID}
	var pinned, archived int
	var updatedAt int64
	err = transaction.QueryRow(
		`SELECT title, pinned, archived, updated_at FROM chat_metadata WHERE project_id = ? AND session_id = ?`,
		projectID, sessionID,
	).Scan(&meta.Title, &pinned, &archived, &updatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		transaction.Rollback()
		return ChatMetadata{}, err
	}
	if err == nil {
		meta.Pinned = pinned != 0
		meta.Archived = archived != 0
	}

	if update.Title != nil {
		meta.Title = strings.TrimSpace(*update.Title)
	}
	if update.Pinned != nil {
		meta.Pinned = *update.Pinned
	}
	if update.Archived != nil {
		meta.Archived = *update.Archived
	}
	meta.UpdatedAt = now

	if meta.Title == "" && !meta.Pinned && !meta.Archived {
		if _, err := transaction.Exec(
			`DELETE FROM chat_metadata WHERE project_id = ? AND session_id = ?`,
			projectID, sessionID,
		); err != nil {
			transaction.Rollback()
			return ChatMetadata{}, err
		}
		return meta, transaction.Commit()
	}

	pinnedInt := 0
	if meta.Pinned {
		pinnedInt = 1
	}
	archivedInt := 0
	if meta.Archived {
		archivedInt = 1
	}
	if _, err := transaction.Exec(
		`INSERT INTO chat_metadata (project_id, session_id, title, pinned, archived, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(project_id, session_id) DO UPDATE SET
			title = excluded.title,
			pinned = excluded.pinned,
			archived = excluded.archived,
			updated_at = excluded.updated_at`,
		projectID, sessionID, meta.Title, pinnedInt, archivedInt, now.Unix(),
	); err != nil {
		transaction.Rollback()
		return ChatMetadata{}, err
	}
	return meta, transaction.Commit()
}
