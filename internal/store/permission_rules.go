package store

import "time"

// PermissionRule lets Ducorin allow a permission request by itself. Project "" means every project;
// Pattern is how the request's command starts (for tools that run commands).
type PermissionRule struct {
	ID        int64     `json:"id"`
	Project   string    `json:"project"`
	Tool      string    `json:"tool"`
	Pattern   string    `json:"pattern"`
	CreatedAt time.Time `json:"createdAt"`
}

func (store *Store) PermissionRules() ([]PermissionRule, error) {
	rows, err := store.db.Query(`SELECT id, project, tool, pattern, created_at FROM permission_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []PermissionRule{}
	for rows.Next() {
		var rule PermissionRule
		var createdAt int64
		if err := rows.Scan(&rule.ID, &rule.Project, &rule.Tool, &rule.Pattern, &createdAt); err != nil {
			return nil, err
		}
		rule.CreatedAt = time.Unix(createdAt, 0)
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func (store *Store) AddPermissionRule(rule PermissionRule) (PermissionRule, error) {
	result, err := store.db.Exec(
		`INSERT INTO permission_rules (project, tool, pattern, created_at) VALUES (?, ?, ?, ?)`,
		rule.Project, rule.Tool, rule.Pattern, rule.CreatedAt.Unix(),
	)
	if err != nil {
		return PermissionRule{}, err
	}
	rule.ID, err = result.LastInsertId()
	return rule, err
}

func (store *Store) DeletePermissionRule(id int64) error {
	_, err := store.db.Exec(`DELETE FROM permission_rules WHERE id = ?`, id)
	return err
}
