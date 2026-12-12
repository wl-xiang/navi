package store

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *Store) Backup(ctx context.Context) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot := filepath.Join(s.dataDir, fmt.Sprintf(".backup-%d.db", time.Now().UnixNano()))
	defer os.Remove(snapshot)
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", snapshot); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	if err := addZipFile(writer, "navi.db", snapshot); err != nil {
		return nil, err
	}
	filesDir := filepath.Join(s.dataDir, "files")
	entries, err := os.ReadDir(filesDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err = addZipFile(writer, "files/"+entry.Name(), filepath.Join(filesDir, entry.Name())); err != nil {
			return nil, err
		}
	}
	if err = writer.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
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

func (s *Store) Restore(ctx context.Context, archive []byte) error {
	if len(archive) > 512*1024*1024 {
		return fmt.Errorf("备份文件过大")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("备份压缩包无效")
	}
	newDir := s.dataDir + ".restore-" + fmt.Sprint(time.Now().UnixNano())
	if err = os.MkdirAll(newDir, 0o750); err != nil {
		return err
	}
	defer os.RemoveAll(newDir)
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
		if total > 1024*1024*1024 {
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
		_, copyErr := io.Copy(file, io.LimitReader(source, 1024*1024*1024))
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
	backupDir := s.dataDir + ".before-restore-" + time.Now().UTC().Format("20060102-150405")
	if err = s.db.Close(); err != nil {
		return err
	}
	if err = os.Rename(s.dataDir, backupDir); err != nil {
		return err
	}
	if err = os.Rename(newDir, s.dataDir); err != nil {
		_ = os.Rename(backupDir, s.dataDir)
		reopened, _ := Open(s.dataDir)
		if reopened != nil {
			s.db = reopened.db
		}
		return err
	}
	reopened, err := Open(s.dataDir)
	if err != nil {
		return err
	}
	s.db = reopened.db
	return nil
}
