package store

import (
	"database/sql"
	"errors"
	"time"
)

// ScheduleSource says where a schedule was made: in the app, or in a project's .ducorin/schedules.json.
type ScheduleSource string

const (
	ScheduleFromApp  ScheduleSource = "app"
	ScheduleFromFile ScheduleSource = "file"
)

// Schedule runs an agent with a prompt on a cron timetable. A file schedule waits for Approved
// before it runs, and needs approving again when its entry in the file changes (FileHash).
type Schedule struct {
	ID             int64          `json:"id"`
	Project        string         `json:"project"`
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	Cron           string         `json:"cron"`
	Agent          string         `json:"agent"`
	Model          string         `json:"model"`
	Mode           string         `json:"mode"`
	Prompt         string         `json:"prompt"`
	NewChatEachRun bool           `json:"newChatEachRun"`
	ChatID         string         `json:"chatId"`
	Source         ScheduleSource `json:"source"`
	FileHash       string         `json:"-"`
	Approved       bool           `json:"approved"`
	Enabled        bool           `json:"enabled"`
	LastRunAt      time.Time      `json:"lastRunAt,omitzero"`
	LastResult     string         `json:"lastResult"`
	CreatedAt      time.Time      `json:"createdAt"`
}

const scheduleColumns = `id, project, name, description, cron, agent, model, mode, prompt, new_chat_each_run,
	chat_id, source, file_hash, approved, enabled, last_run_at, last_result, created_at`

func scanSchedule(row interface{ Scan(...any) error }) (Schedule, error) {
	var schedule Schedule
	var lastRunAt, createdAt int64
	err := row.Scan(&schedule.ID, &schedule.Project, &schedule.Name, &schedule.Description, &schedule.Cron,
		&schedule.Agent, &schedule.Model, &schedule.Mode, &schedule.Prompt, &schedule.NewChatEachRun,
		&schedule.ChatID, &schedule.Source, &schedule.FileHash, &schedule.Approved, &schedule.Enabled,
		&lastRunAt, &schedule.LastResult, &createdAt)
	if lastRunAt > 0 {
		schedule.LastRunAt = time.Unix(lastRunAt, 0)
	}
	schedule.CreatedAt = time.Unix(createdAt, 0)
	return schedule, err
}

// Schedules lists every schedule, or one project's when project is not "".
func (store *Store) Schedules(project string) ([]Schedule, error) {
	query := `SELECT ` + scheduleColumns + ` FROM schedules`
	args := []any{}
	if project != "" {
		query += ` WHERE project = ?`
		args = append(args, project)
	}
	rows, err := store.db.Query(query+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	schedules := []Schedule{}
	for rows.Next() {
		schedule, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		schedules = append(schedules, schedule)
	}
	return schedules, rows.Err()
}

// ErrNoSchedule is returned when a schedule id doesn't exist.
var ErrNoSchedule = errors.New("schedule not found")

func (store *Store) Schedule(id int64) (Schedule, error) {
	schedule, err := scanSchedule(store.db.QueryRow(`SELECT `+scheduleColumns+` FROM schedules WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Schedule{}, ErrNoSchedule
	}
	return schedule, err
}

func (store *Store) AddSchedule(schedule Schedule) (Schedule, error) {
	result, err := store.db.Exec(
		`INSERT INTO schedules (project, name, description, cron, agent, model, mode, prompt, new_chat_each_run,
			chat_id, source, file_hash, approved, enabled, last_run_at, last_result, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, 0, '', ?)`,
		schedule.Project, schedule.Name, schedule.Description, schedule.Cron, schedule.Agent, schedule.Model,
		schedule.Mode, schedule.Prompt, schedule.NewChatEachRun, schedule.Source, schedule.FileHash,
		schedule.Approved, schedule.Enabled, schedule.CreatedAt.Unix(),
	)
	if err != nil {
		return Schedule{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Schedule{}, err
	}
	return store.Schedule(id)
}

// UpdateSchedule saves what a person can change: the job itself, whether it runs, and its approval.
func (store *Store) UpdateSchedule(schedule Schedule) error {
	_, err := store.db.Exec(
		`UPDATE schedules SET name = ?, description = ?, cron = ?, agent = ?, model = ?, mode = ?, prompt = ?,
			new_chat_each_run = ?, file_hash = ?, approved = ?, enabled = ?, chat_id = ? WHERE id = ?`,
		schedule.Name, schedule.Description, schedule.Cron, schedule.Agent, schedule.Model, schedule.Mode,
		schedule.Prompt, schedule.NewChatEachRun, schedule.FileHash, schedule.Approved, schedule.Enabled,
		schedule.ChatID, schedule.ID,
	)
	return err
}

// RecordScheduleRun saves the outcome of a run and the chat it used.
func (store *Store) RecordScheduleRun(id int64, at time.Time, result, chatID string) error {
	_, err := store.db.Exec(`UPDATE schedules SET last_run_at = ?, last_result = ?, chat_id = ? WHERE id = ?`,
		at.Unix(), result, chatID, id)
	return err
}

func (store *Store) DeleteSchedule(id int64) error {
	_, err := store.db.Exec(`DELETE FROM schedules WHERE id = ?`, id)
	return err
}
