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
}

type Store struct {
	db *sql.DB
}

// Open opens (or creates) the database file, readable only by this user, and brings the schema up to date.
func Open(path string) (*Store, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	file.Close()

	// secure_delete overwrites deleted data (old password hashes, signed-out sessions) instead of leaving it in free pages.
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=secure_delete(1)")
	if err != nil {
		return nil, err
	}
	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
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
	return transaction.Commit()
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

// SavePushSubscription stores a browser's push address; the same address subscribing again replaces the old row.
func (store *Store) SavePushSubscription(subscription PushSubscription, loginSessionID *int64, now time.Time) error {
	_, err := store.db.Exec(
		`INSERT INTO push_subscriptions (endpoint, p256dh, auth, login_session_id, created_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth,
		   login_session_id = excluded.login_session_id, created_at = excluded.created_at`,
		subscription.Endpoint, subscription.P256dh, subscription.Auth, loginSessionID, now.Unix())
	return err
}

func (store *Store) DeletePushSubscription(endpoint string) error {
	_, err := store.db.Exec("DELETE FROM push_subscriptions WHERE endpoint = ?", endpoint)
	return err
}

// ActivePushSubscriptions returns the Mac's own subscriptions and those whose login is still valid,
// so a signed-out phone stops getting notifications at once.
func (store *Store) ActivePushSubscriptions(usedAfter time.Time) ([]PushSubscription, error) {
	rows, err := store.db.Query(
		`SELECT p.endpoint, p.p256dh, p.auth FROM push_subscriptions p
		 LEFT JOIN login_sessions s ON s.id = p.login_session_id
		 WHERE p.login_session_id IS NULL OR (s.revoked_at IS NULL AND s.last_seen_at >= ?)`,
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
