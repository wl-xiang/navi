package store

import (
	"archive/zip"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxArchiveSize     = 512 * 1024 * 1024
	maxRestoreExpanded = 1024 * 1024 * 1024
)

// BackupTo 直接把备份写入目标流，避免在大站点上把整个压缩包读进内存。
func (s *Store) BackupTo(ctx context.Context, target io.Writer) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot := filepath.Join(s.dataDir, fmt.Sprintf(".backup-%d.db", time.Now().UnixNano()))
	defer os.Remove(snapshot)
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", snapshot); err != nil {
		return err
	}
	writer := zip.NewWriter(target)
	if err := addZipFile(writer, "navi.db", snapshot); err != nil {
		writer.Close()
		return err
	}
	filesDir := filepath.Join(s.dataDir, "files")
	entries, err := os.ReadDir(filesDir)
	if err != nil {
		writer.Close()
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err = addZipFile(writer, "files/"+entry.Name(), filepath.Join(filesDir, entry.Name())); err != nil {
			writer.Close()
			return err
		}
	}
	return writer.Close()
}

func addZipFile(writer *zip.Writer, name, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	header.Method = zip.Deflate
	target, err := writer.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, file)
	return err
}

// RestoreFile 从磁盘上的压缩包恢复整站数据。
// 恢复前会停止后台抓取与检测任务，避免旧任务写入恢复后的数据库。
func (s *Store) RestoreFile(ctx context.Context, path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() > maxArchiveSize {
		return fmt.Errorf("备份文件过大")
	}
	archive, err := os.Open(path)
	if err != nil {
		return err
	}
	defer archive.Close()
	reader, err := zip.NewReader(archive, info.Size())
	if err != nil {
		return fmt.Errorf("备份压缩包无效")
	}
	newDir := s.dataDir + ".restore-" + fmt.Sprint(time.Now().UnixNano())
	if err = os.MkdirAll(newDir, 0o750); err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(newDir)
		}
	}()
	foundDB := false
	var total int64
	for _, entry := range reader.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		name := filepath.Clean(entry.Name)
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") || !(name == "navi.db" || strings.HasPrefix(filepath.ToSlash(name), "files/")) {
			return fmt.Errorf("备份包含非法文件")
		}
		total += int64(entry.UncompressedSize64)
		if total > maxRestoreExpanded {
			return fmt.Errorf("备份解压后过大")
		}
		target := filepath.Join(newDir, name)
		if err = os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		source, err := entry.Open()
		if err != nil {
			return err
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			source.Close()
			return err
		}
		_, copyErr := io.Copy(file, io.LimitReader(source, maxRestoreExpanded))
		closeErr := file.Close()
		source.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if name == "navi.db" {
			foundDB = true
		}
	}
	if !foundDB {
		return fmt.Errorf("备份缺少 navi.db")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(newDir, "navi.db"))+"?_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	var integrity string
	err = db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integrity)
	if err == nil {
		var count int
		err = db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count)
		if err == nil && count == 0 {
			err = fmt.Errorf("备份没有用户")
		}
	}
	db.Close()
	if err != nil || integrity != "ok" {
		return fmt.Errorf("备份数据库校验失败")
	}
	restored, err := Open(newDir)
	if err != nil {
		return err
	}
	if _, err = restored.db.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		restored.Close()
		return err
	}
	if err = restored.Close(); err != nil {
		return err
	}

	// 切换数据库前先停止后台任务，避免旧任务写入恢复后的库。
	s.stopTasks()
	defer s.startTasks()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		if err = s.db.Close(); err != nil {
			return err
		}
	}
	backupDir := s.dataDir + ".before-restore-" + time.Now().UTC().Format("20060102-150405")
	if err = os.Rename(s.dataDir, backupDir); err != nil {
		s.reopenCurrent()
		return err
	}
	if err = os.Rename(newDir, s.dataDir); err != nil {
		_ = os.Rename(backupDir, s.dataDir)
		s.reopenCurrent()
		return err
	}
	cleanup = false
	if err = s.reopenCurrent(); err != nil {
		// 新库无法打开时回滚到恢复前的副本。
		failed := s.dataDir + ".failed-" + fmt.Sprint(time.Now().UnixNano())
		_ = os.Rename(s.dataDir, failed)
		os.RemoveAll(failed)
		if rbErr := os.Rename(backupDir, s.dataDir); rbErr == nil {
			s.reopenCurrent()
		}
		return fmt.Errorf("恢复后的数据库无法打开：%w", err)
	}
	cleanupRestoreCopies(s.dataDir, 3)
	return nil
}

// cleanupRestoreCopies 只保留最近几份恢复前副本，避免磁盘被历史副本占满。
func cleanupRestoreCopies(dataDir string, keep int) {
	prefix := filepath.Base(dataDir) + ".before-restore-"
	parent := filepath.Dir(dataDir)
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	copies := []string{}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		copies = append(copies, entry.Name())
	}
	if len(copies) <= keep {
		return
	}
	sort.Strings(copies)
	for _, name := range copies[:len(copies)-keep] {
		_ = os.RemoveAll(filepath.Join(parent, name))
	}
}

// reopenCurrent 重新打开当前数据目录；失败时数据库标记为不可用。
func (s *Store) reopenCurrent() error {
	restored, err := Open(s.dataDir)
	if err != nil {
		s.db = nil
		return err
	}
	s.db = restored.db
	return nil
}
