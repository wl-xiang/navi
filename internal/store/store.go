package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
	"navi/migrations"
)

type Store struct {
	mu      sync.RWMutex
	db      *sql.DB
	dataDir string
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "files"), 0o750); err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	dsn := "file:" + filepath.ToSlash(filepath.Join(absolute, "navi.db")) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')))"); err != nil {
		db.Close()
		return nil, err
	}
	entries, err := migrations.Files.ReadDir(".")
	if err != nil {
		db.Close()
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		version, _ := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0])
		var exists int
		_ = db.QueryRow("SELECT 1 FROM schema_migrations WHERE version=?", version).Scan(&exists)
		if exists == 1 {
			continue
		}
		content, readErr := migrations.Files.ReadFile(entry.Name())
		if readErr != nil {
			db.Close()
			return nil, readErr
		}
		if _, err = db.Exec(string(content)); err != nil {
			db.Close()
			return nil, fmt.Errorf("迁移 %s: %w", entry.Name(), err)
		}
	}
	return &Store{db: db, dataDir: absolute}, nil
}

func (s *Store) Close() error    { s.mu.Lock(); defer s.mu.Unlock(); return s.db.Close() }
func (s *Store) DataDir() string { s.mu.RLock(); defer s.mu.RUnlock(); return s.dataDir }
func (s *Store) DB() *sql.DB     { return s.db }
func Now() string                { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
func (s *Store) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
