package agent

import (
	_ "embed"
	"errors"
	"fmt"
	"sync"
	"time"
)

//go:embed prompt.md
var addonPrompt string

var (
	ErrAddonNotFound = errors.New("add-on not found")
	ErrAddonExists   = errors.New("add-on already exists")

	errNoStorage = errors.New("add-on storage is not configured")
)

type Record struct {
	ID       string
	Manifest string
	Enabled  bool
	Removed  bool
	AddedAt  time.Time
}

type Records interface {
	AgentRecords() ([]Record, error)
	SaveAgentRecord(Record) error
	DeleteAgentRecord(string) error
}

type Entry struct {
	Manifest Manifest
	Builtin  bool
	Enabled  bool
	Removed  bool
	Problem  string
}

type Catalog struct {
	records Records
	mutex   sync.Mutex
}

func NewCatalog(records Records) *Catalog {
	return &Catalog{records: records}
}

// Prompt returns the instructions a user can give their AI to author an add-on manifest.
func Prompt() string {
	return addonPrompt
}

func (catalog *Catalog) Entries() ([]Entry, error) {
	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()
	return catalog.entriesLocked()
}

func (catalog *Catalog) entriesLocked() ([]Entry, error) {
	var records []Record
	if catalog.records != nil {
		var err error
		records, err = catalog.records.AgentRecords()
		if err != nil {
			return nil, err
		}
	}

	byID := make(map[string]Record, len(records))
	for _, record := range records {
		byID[record.ID] = record
	}

	builtins := Builtins()
	builtinIDs := make(map[string]bool, len(builtins))
	entries := make([]Entry, 0, len(builtins)+len(records))

	for _, manifest := range builtins {
		builtinIDs[manifest.ID] = true
		entry := Entry{
			Manifest: manifest,
			Builtin:  true,
			Enabled:  true,
		}
		if record, ok := byID[manifest.ID]; ok {
			entry.Enabled = record.Enabled
			entry.Removed = record.Removed
		}
		entries = append(entries, entry)
	}

	for _, record := range records {
		if builtinIDs[record.ID] {
			continue
		}
		manifest, err := Parse([]byte(record.Manifest))
		if err != nil {
			entries = append(entries, Entry{
				Manifest: Manifest{ID: record.ID, Name: record.ID},
				Removed:  record.Removed,
				Problem:  err.Error(),
			})
			continue
		}
		entries = append(entries, Entry{
			Manifest: manifest,
			Enabled:  record.Enabled,
			Removed:  record.Removed,
		})
	}

	return entries, nil
}

func (catalog *Catalog) Get(id string) (Entry, error) {
	entries, err := catalog.Entries()
	if err != nil {
		return Entry{}, err
	}
	for _, entry := range entries {
		if entry.Manifest.ID == id {
			return entry, nil
		}
	}
	return Entry{}, ErrAddonNotFound
}

// Check validates a candidate add-on manifest and refuses protocols or IDs reserved for built-ins.
func (catalog *Catalog) Check(data []byte) (Manifest, error) {
	manifest, err := Parse(data)
	if err != nil {
		return Manifest{}, err
	}
	switch manifest.Protocol {
	case "claude":
		return Manifest{}, errors.New("only the built-in Claude Code can use protocol claude")
	case "command":
		return Manifest{}, errors.New("protocol command is not supported yet")
	}
	if isBuiltinID(manifest.ID) {
		return Manifest{}, fmt.Errorf("id %q belongs to a built-in agent", manifest.ID)
	}
	return manifest, nil
}

func (catalog *Catalog) Add(data []byte) (Manifest, error) {
	manifest, err := catalog.Check(data)
	if err != nil {
		return Manifest{}, err
	}
	if catalog.records == nil {
		return Manifest{}, errNoStorage
	}

	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()

	records, err := catalog.records.AgentRecords()
	if err != nil {
		return Manifest{}, err
	}
	for _, record := range records {
		if record.ID == manifest.ID {
			return Manifest{}, ErrAddonExists
		}
	}

	err = catalog.records.SaveAgentRecord(Record{
		ID:       manifest.ID,
		Manifest: string(data),
		Enabled:  true,
		AddedAt:  time.Now(),
	})
	if err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func (catalog *Catalog) SetEnabled(id string, enabled bool) error {
	if catalog.records == nil {
		return errNoStorage
	}

	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()

	records, err := catalog.records.AgentRecords()
	if err != nil {
		return err
	}
	existing, found := findRecord(records, id)

	if isBuiltinID(id) {
		record := Record{
			ID:      id,
			Enabled: enabled,
			AddedAt: time.Now(),
		}
		if found {
			record = existing
			record.Enabled = enabled
		}
		return catalog.records.SaveAgentRecord(record)
	}

	if !found {
		return ErrAddonNotFound
	}
	existing.Enabled = enabled
	return catalog.records.SaveAgentRecord(existing)
}

func (catalog *Catalog) Remove(id string) error {
	if catalog.records == nil {
		return errNoStorage
	}

	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()

	records, err := catalog.records.AgentRecords()
	if err != nil {
		return err
	}
	existing, found := findRecord(records, id)

	if isBuiltinID(id) {
		record := Record{
			ID:      id,
			Enabled: false,
			Removed: true,
			AddedAt: time.Now(),
		}
		if found {
			record = existing
			record.Enabled = false
			record.Removed = true
		}
		return catalog.records.SaveAgentRecord(record)
	}

	if !found {
		return ErrAddonNotFound
	}
	return catalog.records.DeleteAgentRecord(id)
}

func (catalog *Catalog) Restore(id string) error {
	if catalog.records == nil {
		return errNoStorage
	}
	if !isBuiltinID(id) {
		return ErrAddonNotFound
	}

	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()

	return catalog.records.DeleteAgentRecord(id)
}

func isBuiltinID(id string) bool {
	for _, manifest := range Builtins() {
		if manifest.ID == id {
			return true
		}
	}
	return false
}

func findRecord(records []Record, id string) (Record, bool) {
	for _, record := range records {
		if record.ID == id {
			return record, true
		}
	}
	return Record{}, false
}
