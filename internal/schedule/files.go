package schedule

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"ducorin/internal/store"
)

// FilePath is where a project keeps schedules its agent wrote, relative to the project folder.
const FilePath = ".ducorin/schedules.json"

const maxFileBytes = 64 << 10

// FileEntry is one schedule in .ducorin/schedules.json.
type FileEntry struct {
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Cron           string `json:"cron"`
	Agent          string `json:"agent,omitempty"`
	Model          string `json:"model,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Prompt         string `json:"prompt"`
	NewChatEachRun bool   `json:"newChatEachRun,omitempty"`
}

type scheduleFile struct {
	Schedules []FileEntry `json:"schedules"`
}

// SyncFiles brings every project's file schedules up to date.
func (scheduler *Scheduler) SyncFiles() {
	if scheduler.Projects == nil {
		return
	}
	projects, err := scheduler.Projects()
	if err != nil {
		log.Printf("schedule files: %v", err)
		return
	}
	for _, project := range projects {
		if err := scheduler.SyncFile(project); err != nil {
			log.Printf("schedule file in %s: %v", project, err)
		}
	}
}

// SyncFile reads a project's .ducorin/schedules.json into the schedule list. A new or changed entry
// waits for approval in the app, because a file in a cloned repository must never start an agent by itself.
func (scheduler *Scheduler) SyncFile(project string) error {
	if scheduler.ProjectFolder == nil {
		return nil
	}
	folder, err := scheduler.ProjectFolder(project)
	if err != nil || folder == "" {
		return err
	}
	entries, err := readFile(filepath.Join(folder, FilePath))
	if err != nil {
		return err
	}
	scheduler.mutex.Lock()
	defer scheduler.mutex.Unlock()
	existing, err := scheduler.store.Schedules(project)
	if err != nil {
		return err
	}
	byName := map[string]store.Schedule{}
	for _, schedule := range existing {
		if schedule.Source == store.ScheduleFromFile {
			byName[schedule.Name] = schedule
		}
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if seen[entry.Name] {
			continue
		}
		seen[entry.Name] = true
		hash := entryHash(entry)
		schedule := store.Schedule{
			Project: project, Name: entry.Name, Description: entry.Description, Cron: entry.Cron,
			Agent: entry.Agent, Model: entry.Model, Mode: entry.Mode, Prompt: entry.Prompt,
			NewChatEachRun: entry.NewChatEachRun, Source: store.ScheduleFromFile, FileHash: hash,
		}
		if err := Check(schedule); err != nil {
			log.Printf("schedule file in %s: skipping %q: %v", project, entry.Name, err)
			continue
		}
		previous, known := byName[entry.Name]
		switch {
		case !known:
			schedule.Enabled = true
			schedule.CreatedAt = scheduler.now()
			if _, err := scheduler.store.AddSchedule(schedule); err != nil {
				return err
			}
		case previous.FileHash != hash:
			schedule.ID = previous.ID
			schedule.Enabled = previous.Enabled
			schedule.ChatID = previous.ChatID
			if err := scheduler.store.UpdateSchedule(schedule); err != nil {
				return err
			}
		}
	}
	for name, schedule := range byName {
		if !seen[name] {
			if err := scheduler.store.DeleteSchedule(schedule.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func readFile(path string) ([]FileEntry, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, errors.New(FilePath + " is larger than 64 KB")
	}
	var parsed scheduleFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, errors.New(FilePath + " isn't valid JSON: " + err.Error())
	}
	return parsed.Schedules, nil
}

func entryHash(entry FileEntry) string {
	encoded, _ := json.Marshal(entry)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
