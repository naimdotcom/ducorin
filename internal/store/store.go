package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	_ "modernc.org/sqlite"
)

// Each entry upgrades the schema by one version; PRAGMA user_version records how many have run.
// Never edit a released entry: append a new one.
var migrations = []string{
	`CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	CREATE TABLE login_sessions (
		id           INTEGER PRIMARY KEY,
		token_hash   TEXT NOT NULL UNIQUE,
		method       TEXT NOT NULL,
		ip           TEXT NOT NULL,
		user_agent   TEXT NOT NULL,
		created_at   INTEGER NOT NULL,
		last_seen_at INTEGER NOT NULL,
		revoked_at   INTEGER
	);`,
	// login_session_id is NULL for a browser on the Mac itself, which needs no login.
	`CREATE TABLE push_subscriptions (
		id               INTEGER PRIMARY KEY,
		endpoint         TEXT NOT NULL UNIQUE,
		p256dh           TEXT NOT NULL,
		auth             TEXT NOT NULL,
		login_session_id INTEGER,
		created_at       INTEGER NOT NULL
	);`,
	`ALTER TABLE push_subscriptions ADD COLUMN expired_at INTEGER;`,
	`CREATE TABLE usage_events (
		dedup_key          TEXT PRIMARY KEY,
		project_id         TEXT NOT NULL,
		project_name       TEXT NOT NULL,
		timestamp          INTEGER NOT NULL,
		model              TEXT NOT NULL,
		speed              TEXT NOT NULL,
		input_tokens       INTEGER NOT NULL,
		output_tokens      INTEGER NOT NULL,
		cache_read_tokens  INTEGER NOT NULL,
		cache_5m_tokens    INTEGER NOT NULL,
		cache_1h_tokens    INTEGER NOT NULL,
		cache_write_tokens INTEGER NOT NULL
	);`,
	`CREATE TABLE chat_metadata (
		project_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		title      TEXT NOT NULL DEFAULT '',
		pinned     INTEGER NOT NULL DEFAULT 0,
		archived   INTEGER NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL,
		PRIMARY KEY (project_id, session_id)
	);`,
	`CREATE TABLE approval_history (
		id            INTEGER PRIMARY KEY,
		project_id    TEXT NOT NULL,
		project_name  TEXT NOT NULL,
		session_id    TEXT NOT NULL,
		tool_name     TEXT NOT NULL,
		input_summary TEXT NOT NULL,
		outcome       TEXT NOT NULL,
		answered_by   TEXT NOT NULL,
		asked_at      INTEGER NOT NULL,
		answered_at   INTEGER NOT NULL
	);
	CREATE INDEX idx_approval_history_answered_at ON approval_history(answered_at DESC, id DESC);`,
	`CREATE TABLE saved_prompts (
		id         INTEGER PRIMARY KEY,
		title      TEXT NOT NULL,
		body       TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);`,
	`CREATE TABLE chat_run_settings (
		project_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		model      TEXT NOT NULL DEFAULT '',
		mode       TEXT NOT NULL DEFAULT '',
		effort     TEXT NOT NULL DEFAULT '',
		updated_at INTEGER NOT NULL,
		PRIMARY KEY (project_id, session_id)
	);`,
	`CREATE TABLE agents (
		id       TEXT PRIMARY KEY,
		manifest TEXT NOT NULL DEFAULT '',
		enabled  INTEGER NOT NULL DEFAULT 1,
		removed  INTEGER NOT NULL DEFAULT 0,
		added_at INTEGER NOT NULL
	);`,
	`CREATE TABLE projects (
		path     TEXT PRIMARY KEY,
		added_at INTEGER NOT NULL
	);`,
	`ALTER TABLE usage_events ADD COLUMN agent TEXT NOT NULL DEFAULT 'claude';
	CREATE INDEX idx_usage_events_agent ON usage_events(agent);
	CREATE TABLE model_prices (
		model_key        TEXT PRIMARY KEY,
		openrouter_id    TEXT NOT NULL DEFAULT '',
		input_per_m      REAL NOT NULL,
		output_per_m     REAL NOT NULL,
		cache_read_per_m REAL NOT NULL DEFAULT 0,
		cache_write_5m_m REAL NOT NULL DEFAULT 0,
		cache_write_1h_m REAL NOT NULL DEFAULT 0,
		source           TEXT NOT NULL DEFAULT 'openrouter',
		updated_at       INTEGER NOT NULL
	);`,
	`CREATE TABLE agent_capabilities (
		agent_id     TEXT NOT NULL,
		folder       TEXT NOT NULL,
		capabilities TEXT NOT NULL,
		fetched_at   INTEGER NOT NULL,
		PRIMARY KEY (agent_id, folder)
	);`,
	`CREATE TABLE permission_rules (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		project    TEXT NOT NULL DEFAULT '',
		tool       TEXT NOT NULL,
		pattern    TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	);`,
	`CREATE TABLE schedules (
		id                INTEGER PRIMARY KEY AUTOINCREMENT,
		project           TEXT NOT NULL,
		name              TEXT NOT NULL,
		description       TEXT NOT NULL DEFAULT '',
		cron              TEXT NOT NULL,
		agent             TEXT NOT NULL DEFAULT '',
		model             TEXT NOT NULL DEFAULT '',
		mode              TEXT NOT NULL DEFAULT '',
		prompt            TEXT NOT NULL,
		new_chat_each_run INTEGER NOT NULL DEFAULT 0,
		chat_id           TEXT NOT NULL DEFAULT '',
		source            TEXT NOT NULL DEFAULT 'app',
		file_hash         TEXT NOT NULL DEFAULT '',
		approved          INTEGER NOT NULL DEFAULT 1,
		enabled           INTEGER NOT NULL DEFAULT 1,
		last_run_at       INTEGER NOT NULL DEFAULT 0,
		last_result       TEXT NOT NULL DEFAULT '',
		created_at        INTEGER NOT NULL
	);
	CREATE INDEX idx_schedules_project ON schedules(project);`,
	`CREATE TABLE passkeys (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		credential_id TEXT NOT NULL UNIQUE,
		credential    TEXT NOT NULL,
		name          TEXT NOT NULL,
		created_at    INTEGER NOT NULL,
		last_used_at  INTEGER NOT NULL DEFAULT 0
	);`,
}

type Store struct {
	db   *sql.DB
	path string
}

// Open opens (or creates) the database file, readable only by this user, and brings the schema up to date.
func Open(path string) (*Store, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	file.Close()
	if err := enforceDatabasePermissions(path); err != nil {
		return nil, err
	}

	// secure_delete overwrites deleted data (old password hashes, signed-out sessions) instead of leaving it in free pages.
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=secure_delete(1)")
	if err != nil {
		return nil, err
	}
	store := &Store{db: db, path: path}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := enforceDatabasePermissions(path); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

// enforceDatabasePermissions ensures tether.db and its WAL/SHM sidecar files are 0600.
func enforceDatabasePermissions(path string) error {
	for _, target := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Chmod(target, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (store *Store) Close() error {
	return store.db.Close()
}

func (store *Store) migrate() error {
	var version int
	if err := store.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for index := version; index < len(migrations); index++ {
		transaction, err := store.db.Begin()
		if err != nil {
			return err
		}
		if _, err := transaction.Exec(migrations[index]); err != nil {
			transaction.Rollback()
			return fmt.Errorf("migration %d: %w", index+1, err)
		}
		if _, err := transaction.Exec(fmt.Sprintf("PRAGMA user_version = %d", index+1)); err != nil {
			transaction.Rollback()
			return err
		}
		if err := transaction.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Setting returns the stored value and whether it exists.
func (store *Store) Setting(key string) (string, bool, error) {
	var value string
	err := store.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value, err == nil, err
}

// SetSettings writes several settings at once, so a partial update can never be saved.
func (store *Store) SetSettings(values map[string]string) error {
	transaction, err := store.db.Begin()
	if err != nil {
		return err
	}
	for key, value := range values {
		_, err := transaction.Exec(
			"INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
			key, value)
		if err != nil {
			transaction.Rollback()
			return err
		}
	}
	if err := transaction.Commit(); err != nil {
		return err
	}
	return enforceDatabasePermissions(store.path)
}

type LoginSession struct {
	ID         int64
	Method     string
	IP         string
	UserAgent  string
	CreatedAt  time.Time
	LastSeenAt time.Time
}

func (store *Store) CreateLoginSession(tokenHash, method, ip, userAgent string, now time.Time) error {
	_, err := store.db.Exec(
		`INSERT INTO login_sessions (token_hash, method, ip, user_agent, created_at, last_seen_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		tokenHash, method, ip, userAgent, now.Unix(), now.Unix())
	return err
}

// ActiveLoginSession finds a session that is not revoked and was used after usedAfter.
func (store *Store) ActiveLoginSession(tokenHash string, usedAfter time.Time) (LoginSession, bool, error) {
	var session LoginSession
	var createdAt, lastSeenAt int64
	err := store.db.QueryRow(
		`SELECT id, method, ip, user_agent, created_at, last_seen_at FROM login_sessions
		 WHERE token_hash = ? AND revoked_at IS NULL AND last_seen_at >= ?`,
		tokenHash, usedAfter.Unix(),
	).Scan(&session.ID, &session.Method, &session.IP, &session.UserAgent, &createdAt, &lastSeenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return LoginSession{}, false, nil
	}
	if err != nil {
		return LoginSession{}, false, err
	}
	session.CreatedAt = time.Unix(createdAt, 0)
	session.LastSeenAt = time.Unix(lastSeenAt, 0)
	return session, true, nil
}

func (store *Store) TouchLoginSession(id int64, ip string, now time.Time) error {
	_, err := store.db.Exec("UPDATE login_sessions SET last_seen_at = ?, ip = ? WHERE id = ?", now.Unix(), ip, id)
	return err
}

func (store *Store) RevokeLoginSession(id int64, now time.Time) error {
	_, err := store.db.Exec("UPDATE login_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL", now.Unix(), id)
	return err
}

// ActiveLoginSessions lists sessions that are not revoked and were used after usedAfter, most recent first.
func (store *Store) ActiveLoginSessions(usedAfter time.Time) ([]LoginSession, error) {
	rows, err := store.db.Query(
		`SELECT id, method, ip, user_agent, created_at, last_seen_at FROM login_sessions
		 WHERE revoked_at IS NULL AND last_seen_at >= ? ORDER BY last_seen_at DESC`,
		usedAfter.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sessions := []LoginSession{}
	for rows.Next() {
		var session LoginSession
		var createdAt, lastSeenAt int64
		if err := rows.Scan(&session.ID, &session.Method, &session.IP, &session.UserAgent, &createdAt, &lastSeenAt); err != nil {
			return nil, err
		}
		session.CreatedAt = time.Unix(createdAt, 0)
		session.LastSeenAt = time.Unix(lastSeenAt, 0)
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

// RevokeOtherLoginSessions signs out every session except keepID (pass 0 to sign out all).
func (store *Store) RevokeOtherLoginSessions(keepID int64, now time.Time) error {
	_, err := store.db.Exec("UPDATE login_sessions SET revoked_at = ? WHERE revoked_at IS NULL AND id != ?", now.Unix(), keepID)
	return err
}

func (store *Store) DeleteSetting(key string) error {
	_, err := store.db.Exec("DELETE FROM settings WHERE key = ?", key)
	return err
}

type PushSubscription struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// SavePushSubscription stores a browser's push address; the same address subscribing again replaces the old row,
// unless it was previously marked expired (returns expired=true without re-enabling it).
func (store *Store) SavePushSubscription(subscription PushSubscription, loginSessionID *int64, now time.Time) (bool, error) {
	var expiredAt sql.NullInt64
	err := store.db.QueryRow("SELECT expired_at FROM push_subscriptions WHERE endpoint = ?", subscription.Endpoint).Scan(&expiredAt)
	if err == nil && expiredAt.Valid {
		return true, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	_, err = store.db.Exec(
		`INSERT INTO push_subscriptions (endpoint, p256dh, auth, login_session_id, created_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth,
		   login_session_id = excluded.login_session_id, created_at = excluded.created_at
		 WHERE push_subscriptions.expired_at IS NULL`,
		subscription.Endpoint, subscription.P256dh, subscription.Auth, loginSessionID, now.Unix())
	return false, err
}

func (store *Store) ExpirePushSubscription(endpoint string, now time.Time) error {
	_, err := store.db.Exec("UPDATE push_subscriptions SET expired_at = ? WHERE endpoint = ? AND expired_at IS NULL", now.Unix(), endpoint)
	return err
}

func (store *Store) DeletePushSubscription(endpoint string) error {
	_, err := store.db.Exec("DELETE FROM push_subscriptions WHERE endpoint = ?", endpoint)
	return err
}

// ActivePushSubscriptions returns the Mac's own subscriptions and those whose login is still valid,
// excluding expired endpoints, so a signed-out or dead phone stops getting notifications at once.
func (store *Store) ActivePushSubscriptions(usedAfter time.Time) ([]PushSubscription, error) {
	rows, err := store.db.Query(
		`SELECT p.endpoint, p.p256dh, p.auth FROM push_subscriptions p
		 LEFT JOIN login_sessions s ON s.id = p.login_session_id
		 WHERE p.expired_at IS NULL AND (p.login_session_id IS NULL OR (s.revoked_at IS NULL AND s.last_seen_at >= ?))`,
		usedAfter.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	subscriptions := []PushSubscription{}
	for rows.Next() {
		var subscription PushSubscription
		if err := rows.Scan(&subscription.Endpoint, &subscription.P256dh, &subscription.Auth); err != nil {
			return nil, err
		}
		subscriptions = append(subscriptions, subscription)
	}
	return subscriptions, rows.Err()
}

type UsageEvent struct {
	DedupKey         string
	Agent            string
	ProjectID        string
	ProjectName      string
	Timestamp        time.Time
	Model            string
	Speed            string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	Cache5mTokens    int64
	Cache1hTokens    int64
	CacheWriteTokens int64
}

type ModelPrice struct {
	ModelKey       string
	OpenRouterID   string
	InputPerM      float64
	OutputPerM     float64
	CacheReadPerM  float64
	CacheWrite5mM  float64
	CacheWrite1hM  float64
	Source         string
	UpdatedAt      time.Time
}

func (event UsageEvent) TotalTokens() int64 {
	return event.InputTokens + event.OutputTokens + event.CacheReadTokens + event.CacheWriteTokens
}

// UpsertUsageEvents writes changed usage events in one transaction, keeping whichever copy has more tokens.
func (store *Store) UpsertUsageEvents(events []UsageEvent) error {
	if len(events) == 0 {
		return nil
	}
	transaction, err := store.db.Begin()
	if err != nil {
		return err
	}
	statement, err := transaction.Prepare(`
		INSERT INTO usage_events (
			dedup_key, agent, project_id, project_name, timestamp, model, speed,
			input_tokens, output_tokens, cache_read_tokens, cache_5m_tokens, cache_1h_tokens, cache_write_tokens
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(dedup_key) DO UPDATE SET
			agent = excluded.agent,
			project_id = excluded.project_id,
			project_name = excluded.project_name,
			timestamp = excluded.timestamp,
			model = excluded.model,
			speed = excluded.speed,
			input_tokens = excluded.input_tokens,
			output_tokens = excluded.output_tokens,
			cache_read_tokens = excluded.cache_read_tokens,
			cache_5m_tokens = excluded.cache_5m_tokens,
			cache_1h_tokens = excluded.cache_1h_tokens,
			cache_write_tokens = excluded.cache_write_tokens
		WHERE (excluded.input_tokens + excluded.output_tokens + excluded.cache_read_tokens + excluded.cache_write_tokens)
			> (usage_events.input_tokens + usage_events.output_tokens + usage_events.cache_read_tokens + usage_events.cache_write_tokens)
	`)
	if err != nil {
		transaction.Rollback()
		return err
	}
	for _, event := range events {
		agentID := event.Agent
		if agentID == "" {
			agentID = "claude"
		}
		if _, err := statement.Exec(
			event.DedupKey,
			agentID,
			event.ProjectID,
			event.ProjectName,
			event.Timestamp.Unix(),
			event.Model,
			event.Speed,
			event.InputTokens,
			event.OutputTokens,
			event.CacheReadTokens,
			event.Cache5mTokens,
			event.Cache1hTokens,
			event.CacheWriteTokens,
		); err != nil {
			statement.Close()
			transaction.Rollback()
			return err
		}
	}
	statement.Close()
	return transaction.Commit()
}

func (store *Store) UsageEvents() ([]UsageEvent, error) {
	rows, err := store.db.Query(`
		SELECT dedup_key, agent, project_id, project_name, timestamp, model, speed,
			input_tokens, output_tokens, cache_read_tokens, cache_5m_tokens, cache_1h_tokens, cache_write_tokens
		FROM usage_events
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []UsageEvent{}
	for rows.Next() {
		var event UsageEvent
		var ts int64
		if err := rows.Scan(
			&event.DedupKey,
			&event.Agent,
			&event.ProjectID,
			&event.ProjectName,
			&ts,
			&event.Model,
			&event.Speed,
			&event.InputTokens,
			&event.OutputTokens,
			&event.CacheReadTokens,
			&event.Cache5mTokens,
			&event.Cache1hTokens,
			&event.CacheWriteTokens,
		); err != nil {
			return nil, err
		}
		if event.Agent == "" {
			event.Agent = "claude"
		}
		event.Timestamp = time.Unix(ts, 0)
		events = append(events, event)
	}
	return events, rows.Err()
}

func (store *Store) UpsertModelPrices(prices []ModelPrice) error {
	if len(prices) == 0 {
		return nil
	}
	transaction, err := store.db.Begin()
	if err != nil {
		return err
	}
	statement, err := transaction.Prepare(`
		INSERT INTO model_prices (
			model_key, openrouter_id, input_per_m, output_per_m,
			cache_read_per_m, cache_write_5m_m, cache_write_1h_m, source, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(model_key) DO UPDATE SET
			openrouter_id = excluded.openrouter_id,
			input_per_m = excluded.input_per_m,
			output_per_m = excluded.output_per_m,
			cache_read_per_m = excluded.cache_read_per_m,
			cache_write_5m_m = excluded.cache_write_5m_m,
			cache_write_1h_m = excluded.cache_write_1h_m,
			source = excluded.source,
			updated_at = excluded.updated_at
		WHERE model_prices.source != 'manual' OR excluded.source = 'manual'
	`)
	if err != nil {
		transaction.Rollback()
		return err
	}
	for _, price := range prices {
		source := price.Source
		if source == "" {
			source = "openrouter"
		}
		updatedAt := price.UpdatedAt
		if updatedAt.IsZero() {
			updatedAt = time.Now()
		}
		if _, err := statement.Exec(
			price.ModelKey,
			price.OpenRouterID,
			price.InputPerM,
			price.OutputPerM,
			price.CacheReadPerM,
			price.CacheWrite5mM,
			price.CacheWrite1hM,
			source,
			updatedAt.Unix(),
		); err != nil {
			statement.Close()
			transaction.Rollback()
			return err
		}
	}
	statement.Close()
	return transaction.Commit()
}

func (store *Store) ModelPrices() ([]ModelPrice, error) {
	rows, err := store.db.Query(`
		SELECT model_key, openrouter_id, input_per_m, output_per_m,
			cache_read_per_m, cache_write_5m_m, cache_write_1h_m, source, updated_at
		FROM model_prices
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	prices := []ModelPrice{}
	for rows.Next() {
		var price ModelPrice
		var ts int64
		if err := rows.Scan(
			&price.ModelKey,
			&price.OpenRouterID,
			&price.InputPerM,
			&price.OutputPerM,
			&price.CacheReadPerM,
			&price.CacheWrite5mM,
			&price.CacheWrite1hM,
			&price.Source,
			&ts,
		); err != nil {
			return nil, err
		}
		price.UpdatedAt = time.Unix(ts, 0)
		prices = append(prices, price)
	}
	return prices, rows.Err()
}
