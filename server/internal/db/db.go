package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Store struct {
	db *sql.DB
}

func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return nil, fmt.Errorf("create db directory %q: %w", dir, err)
			}
		}
	}

	dsn := dbPath
	if dbPath != ":memory:" {
		dsn = fmt.Sprintf("file:%s?_journal_mode=WAL&_foreign_keys=ON&_busy_timeout=5000&_synchronous=NORMAL", dbPath)
	} else {
		dsn = "file::memory:?cache=shared&_foreign_keys=ON"
	}

	conn, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// SQLite WAL works best with a single writer connection or small pool.
	// Using MaxOpenConns(1) prevents SQLITE_BUSY under concurrent writes.
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	conn.SetConnMaxLifetime(0)

	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	// Explicitly enforce pragmas
	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA synchronous = NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := conn.Exec(p); err != nil {
			conn.Close()
			return nil, fmt.Errorf("exec %q: %w", p, err)
		}
	}

	s := &Store{db: conn}
	if err := s.migrate(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) JournalMode() (string, error) {
	var mode string
	err := s.db.QueryRow("PRAGMA journal_mode;").Scan(&mode)
	return mode, err
}

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL,
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS admin_credentials (
	id TEXT PRIMARY KEY,
	label TEXT NOT NULL,
	credential_json TEXT NOT NULL,
	created_at DATETIME NOT NULL,
	last_used_at DATETIME
);

CREATE TABLE IF NOT EXISTS discord_guilds (
	guild_id TEXT PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	added_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS mc_servers (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	token_hash TEXT NOT NULL UNIQUE,
	token_prefix TEXT NOT NULL,
	created_at DATETIME NOT NULL,
	rotated_at DATETIME NOT NULL,
	last_connected_at DATETIME
);

CREATE TABLE IF NOT EXISTS users (
	discord_id TEXT PRIMARY KEY,
	discord_username TEXT NOT NULL,
	discord_global_name TEXT NOT NULL DEFAULT '',
	discord_avatar TEXT NOT NULL DEFAULT '',
	mc_uuid TEXT UNIQUE,
	mc_username TEXT NOT NULL DEFAULT '',
	mc_username_updated_at DATETIME,
	mc_last_seen_at DATETIME,
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS guests (
	id TEXT PRIMARY KEY,
	sponsor_discord_id TEXT NOT NULL REFERENCES users(discord_id) ON DELETE CASCADE,
	mc_uuid TEXT NOT NULL UNIQUE,
	mc_username TEXT NOT NULL,
	mc_username_updated_at DATETIME NOT NULL,
	mc_last_seen_at DATETIME,
	programme TEXT NOT NULL,
	is_alumni INTEGER NOT NULL DEFAULT 0,
	pledge_accepted_at DATETIME NOT NULL,
	pledge_version TEXT NOT NULL,
	created_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_guests_sponsor ON guests(sponsor_discord_id);

CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	kind TEXT NOT NULL, -- 'user' or 'admin'
	subject TEXT NOT NULL, -- discord_id or 'admin'
	credential_id TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL,
	expires_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS audit_log (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	actor_type TEXT NOT NULL, -- 'user', 'admin', 'system'
	actor_id TEXT NOT NULL,
	actor_name TEXT NOT NULL DEFAULT '',
	action TEXT NOT NULL,
	target_uuid TEXT NOT NULL DEFAULT '',
	target_name TEXT NOT NULL DEFAULT '',
	details TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_created ON audit_log(created_at DESC);

CREATE TABLE IF NOT EXISTS uploads (
	id TEXT PRIMARY KEY,
	filename TEXT NOT NULL UNIQUE,
	original_name TEXT NOT NULL,
	content_type TEXT NOT NULL,
	size_bytes INTEGER NOT NULL,
	created_at DATETIME NOT NULL
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	return nil
}

func nowUTC() time.Time {
	return time.Now().UTC().Truncate(time.Second)
}
