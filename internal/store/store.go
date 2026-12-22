package store

import (
	"context"
	"database/sql"
	"errors"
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

	// 后台任务生命周期：恢复备份时先取消并等待旧任务退出，再切换数据库，避免旧任务写入新库。
	taskMu       sync.Mutex
	taskCtx      context.Context
	taskStop     context.CancelFunc
	taskStopping bool
	tasks        sync.WaitGroup
}

func Open(dataDir string) (*Store, error) {
	store, err := openStore(dataDir, true)
	if err != nil {
		return nil, err
	}
	return store, nil
}

// openStore 打开数据目录；校验用的临时库传 startTasks=false，避免创建用不到的任务上下文。
func openStore(dataDir string, startTasks bool) (*Store, error) {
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
	if err = runMigrations(db); err != nil {
		db.Close()
		return nil, err
	}
	store := &Store{db: db, dataDir: absolute}
	if startTasks {
		store.startTasks()
	}
	return store, nil
}

// runMigrations 在事务中逐个执行迁移文件，并由运行器统一记录版本号。
func runMigrations(db *sql.DB) error {
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')))"); err != nil {
		return err
	}
	entries, err := migrations.Files.ReadDir(".")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		version, convErr := strconv.Atoi(strings.SplitN(entry.Name(), "_", 2)[0])
		if convErr != nil {
			return fmt.Errorf("迁移文件名无效：%s", entry.Name())
		}
		var exists int
		if err = db.QueryRow("SELECT 1 FROM schema_migrations WHERE version=?", version).Scan(&exists); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if exists == 1 {
			continue
		}
		content, readErr := migrations.Files.ReadFile(entry.Name())
		if readErr != nil {
			return readErr
		}
		tx, txErr := db.Begin()
		if txErr != nil {
			return txErr
		}
		if _, err = tx.Exec(string(content)); err != nil {
			tx.Rollback()
			return fmt.Errorf("迁移 %s: %w", entry.Name(), err)
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO schema_migrations(version) VALUES(?)", version); err != nil {
			tx.Rollback()
			return fmt.Errorf("迁移 %s: %w", entry.Name(), err)
		}
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("迁移 %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func (s *Store) Close() error {
	s.stopTasks()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Available 报告数据库是否可用；恢复失败后请求应直接返回 503，而不是访问已关闭的连接。
func (s *Store) Available() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.db != nil
}

func Now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

// withTx 供已经持有 s.mu 的方法复用，避免重复手写 Begin/Rollback/Commit。
func (s *Store) withTx(ctx context.Context, fn func(*sql.Tx) error) error {
	if s.db == nil {
		return fmt.Errorf("数据库不可用")
	}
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

// BeginTask 登记一个后台任务，返回可取消的上下文；恢复备份期间新任务会被拒绝。
func (s *Store) BeginTask() (context.Context, bool) {
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	if s.taskStopping || s.taskCtx == nil {
		return nil, false
	}
	s.tasks.Add(1)
	return s.taskCtx, true
}

func (s *Store) EndTask() { s.tasks.Done() }

func (s *Store) startTasks() {
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	s.taskStopping = false
	s.taskCtx, s.taskStop = context.WithCancel(context.Background())
}

func (s *Store) stopTasks() {
	s.taskMu.Lock()
	s.taskStopping = true
	if s.taskStop != nil {
		s.taskStop()
	}
	s.taskMu.Unlock()
	s.tasks.Wait()
}
