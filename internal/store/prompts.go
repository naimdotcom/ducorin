package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

var (
	ErrEmptyPromptTitle = errors.New("prompt title is required")
	ErrEmptyPromptBody  = errors.New("prompt text is required")
	ErrPromptNotFound   = errors.New("saved prompt not found")
)

type SavedPrompt struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func validatePrompt(title, body string) (string, string, error) {
	trimmedTitle := strings.TrimSpace(title)
	if trimmedTitle == "" {
		return "", "", ErrEmptyPromptTitle
	}
	if strings.TrimSpace(body) == "" {
		return "", "", ErrEmptyPromptBody
	}
	return trimmedTitle, body, nil
}

func (store *Store) ListPrompts() ([]SavedPrompt, error) {
	rows, err := store.db.Query(
		`SELECT id, title, body, created_at, updated_at
		 FROM saved_prompts
		 ORDER BY updated_at DESC, id DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	prompts := []SavedPrompt{}
	for rows.Next() {
		var prompt SavedPrompt
		var createdAt, updatedAt int64
		if err := rows.Scan(&prompt.ID, &prompt.Title, &prompt.Body, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		prompt.CreatedAt = time.Unix(createdAt, 0)
		prompt.UpdatedAt = time.Unix(updatedAt, 0)
		prompts = append(prompts, prompt)
	}
	return prompts, rows.Err()
}

func (store *Store) CreatePrompt(title, body string, now time.Time) (SavedPrompt, error) {
	cleanTitle, cleanBody, err := validatePrompt(title, body)
	if err != nil {
		return SavedPrompt{}, err
	}
	ts := now.Unix()
	result, err := store.db.Exec(
		`INSERT INTO saved_prompts (title, body, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		cleanTitle, cleanBody, ts, ts,
	)
	if err != nil {
		return SavedPrompt{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return SavedPrompt{}, err
	}
	return SavedPrompt{
		ID:        id,
		Title:     cleanTitle,
		Body:      cleanBody,
		CreatedAt: time.Unix(ts, 0),
		UpdatedAt: time.Unix(ts, 0),
	}, nil
}

func (store *Store) UpdatePrompt(id int64, title, body string, now time.Time) (SavedPrompt, error) {
	cleanTitle, cleanBody, err := validatePrompt(title, body)
	if err != nil {
		return SavedPrompt{}, err
	}
	ts := now.Unix()
	result, err := store.db.Exec(
		`UPDATE saved_prompts SET title = ?, body = ?, updated_at = ? WHERE id = ?`,
		cleanTitle, cleanBody, ts, id,
	)
	if err != nil {
		return SavedPrompt{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return SavedPrompt{}, err
	}
	if affected == 0 {
		return SavedPrompt{}, ErrPromptNotFound
	}
	var prompt SavedPrompt
	var createdAt, updatedAt int64
	err = store.db.QueryRow(
		`SELECT id, title, body, created_at, updated_at FROM saved_prompts WHERE id = ?`,
		id,
	).Scan(&prompt.ID, &prompt.Title, &prompt.Body, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SavedPrompt{}, ErrPromptNotFound
	}
	if err != nil {
		return SavedPrompt{}, err
	}
	prompt.CreatedAt = time.Unix(createdAt, 0)
	prompt.UpdatedAt = time.Unix(updatedAt, 0)
	return prompt, nil
}

func (store *Store) DeletePrompt(id int64) error {
	result, err := store.db.Exec(`DELETE FROM saved_prompts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrPromptNotFound
	}
	return nil
}
