package store

import "time"

const maxApprovalHistoryRows = 1000

// ApprovalHistoryEntry records the resolution of one permission request.
type ApprovalHistoryEntry struct {
	ID           int64     `json:"id"`
	ProjectID    string    `json:"projectId"`
	ProjectName  string    `json:"projectName"`
	SessionID    string    `json:"sessionId"`
	ToolName     string    `json:"toolName"`
	InputSummary string    `json:"inputSummary"`
	Outcome      string    `json:"outcome"`
	AnsweredBy   string    `json:"answeredBy"`
	AskedAt      time.Time `json:"askedAt"`
	AnsweredAt   time.Time `json:"answeredAt"`
}

// RecordApprovalHistory inserts an entry and trims older rows so at most 1000 remain.
func (store *Store) RecordApprovalHistory(entry ApprovalHistoryEntry) error {
	transaction, err := store.db.Begin()
	if err != nil {
		return err
	}
	if _, err := transaction.Exec(
		`INSERT INTO approval_history (
			project_id, project_name, session_id, tool_name, input_summary,
			outcome, answered_by, asked_at, answered_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.ProjectID,
		entry.ProjectName,
		entry.SessionID,
		entry.ToolName,
		entry.InputSummary,
		entry.Outcome,
		entry.AnsweredBy,
		entry.AskedAt.UnixMilli(),
		entry.AnsweredAt.UnixMilli(),
	); err != nil {
		transaction.Rollback()
		return err
	}
	if _, err := transaction.Exec(
		`DELETE FROM approval_history
		 WHERE id NOT IN (
			SELECT id FROM approval_history
			ORDER BY answered_at DESC, id DESC
			LIMIT ?
		 )`,
		maxApprovalHistoryRows,
	); err != nil {
		transaction.Rollback()
		return err
	}
	return transaction.Commit()
}

// ApprovalHistory returns up to limit entries, newest first.
func (store *Store) ApprovalHistory(limit int) ([]ApprovalHistoryEntry, error) {
	if limit <= 0 || limit > maxApprovalHistoryRows {
		limit = maxApprovalHistoryRows
	}
	rows, err := store.db.Query(
		`SELECT id, project_id, project_name, session_id, tool_name, input_summary,
			outcome, answered_by, asked_at, answered_at
		 FROM approval_history
		 ORDER BY answered_at DESC, id DESC
		 LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []ApprovalHistoryEntry{}
	for rows.Next() {
		var entry ApprovalHistoryEntry
		var askedAtMs, answeredAtMs int64
		if err := rows.Scan(
			&entry.ID,
			&entry.ProjectID,
			&entry.ProjectName,
			&entry.SessionID,
			&entry.ToolName,
			&entry.InputSummary,
			&entry.Outcome,
			&entry.AnsweredBy,
			&askedAtMs,
			&answeredAtMs,
		); err != nil {
			return nil, err
		}
		entry.AskedAt = time.UnixMilli(askedAtMs)
		entry.AnsweredAt = time.UnixMilli(answeredAtMs)
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
