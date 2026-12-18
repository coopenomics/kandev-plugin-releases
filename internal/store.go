package internal

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store persists release snapshots and drift start timestamps in SQLite.
type Store struct {
	db *sql.DB
}

// OpenStore initializes the SQLite database inside dataDir.
func OpenStore(dataDir string) (*Store, error) {
	dbPath := filepath.Join(dataDir, "releases.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open releases.db: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`
		PRAGMA journal_mode=WAL;
		PRAGMA busy_timeout=5000;
		CREATE TABLE IF NOT EXISTS snapshots (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			updated_at TEXT NOT NULL,
			payload TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS drift_tracker (
			key TEXT PRIMARY KEY,
			first_seen_at TEXT NOT NULL
		);
	`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init releases.db schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// SaveSnapshot stores the latest ReleaseMatrix JSON.
func (s *Store) SaveSnapshot(ctx context.Context, matrix *ReleaseMatrix) error {
	if s == nil || s.db == nil || matrix == nil {
		return nil
	}
	raw, err := json.Marshal(matrix)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO snapshots(id, updated_at, payload) VALUES(1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET updated_at = excluded.updated_at, payload = excluded.payload
	`, matrix.GeneratedAt.UTC().Format(time.RFC3339), string(raw))
	return err
}

// LoadSnapshot reads the last cached ReleaseMatrix, or returns nil if none exists.
func (s *Store) LoadSnapshot(ctx context.Context) (*ReleaseMatrix, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	var payload string
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM snapshots WHERE id = 1`).Scan(&payload)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m ReleaseMatrix
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// SyncDriftStates updates drift_tracker for active keys and removes cleared ones.
// Returns a map of active key -> first_seen_at.
func (s *Store) SyncDriftStates(ctx context.Context, activeKeys map[string]bool, now time.Time) (map[string]time.Time, error) {
	out := make(map[string]time.Time, len(activeKeys))
	if s == nil || s.db == nil {
		for k := range activeKeys {
			out[k] = now
		}
		return out, nil
	}

	rows, err := s.db.QueryContext(ctx, `SELECT key, first_seen_at FROM drift_tracker`)
	if err != nil {
		return nil, err
	}
	existing := make(map[string]time.Time)
	for rows.Next() {
		var k, ts string
		if err := rows.Scan(&k, &ts); err == nil {
			if t, perr := time.Parse(time.RFC3339, ts); perr == nil {
				existing[k] = t
			}
		}
	}
	_ = rows.Close()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	for k := range existing {
		if !activeKeys[k] {
			_, _ = tx.ExecContext(ctx, `DELETE FROM drift_tracker WHERE key = ?`, k)
		}
	}
	nowStr := now.UTC().Format(time.RFC3339)
	for k := range activeKeys {
		if prev, ok := existing[k]; ok {
			out[k] = prev
		} else {
			_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO drift_tracker(key, first_seen_at) VALUES(?, ?)`, k, nowStr)
			out[k] = now
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}
