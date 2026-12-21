package store

import "time"

// AddedProject is a folder added in Ducorin, which need not have any chat yet.
type AddedProject struct {
	Path    string
	AddedAt time.Time
}

func (store *Store) AddProject(path string, addedAt time.Time) error {
	_, err := store.db.Exec(`INSERT INTO projects (path, added_at) VALUES (?, ?) ON CONFLICT(path) DO NOTHING`, path, addedAt.Unix())
	return err
}

func (store *Store) AddedProjects() ([]AddedProject, error) {
	rows, err := store.db.Query(`SELECT path, added_at FROM projects ORDER BY added_at, path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []AddedProject
	for rows.Next() {
		var project AddedProject
		var addedAt int64
		if err := rows.Scan(&project.Path, &addedAt); err != nil {
			return nil, err
		}
		project.AddedAt = time.Unix(addedAt, 0)
		projects = append(projects, project)
	}
	return projects, rows.Err()
}
