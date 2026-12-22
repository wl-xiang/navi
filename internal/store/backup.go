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
//
// 目录交换全部发生在 dataDir 内部（暂存目录、恢复前副本都放在 dataDir 下），
// 不对外层 dataDir 本身做 rename：Docker 命名卷/绑定挂载下 dataDir 是挂载点，
// rename 挂载点会直接返回 EBUSY，且跨文件系统移动必然失败。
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
	stamp := time.Now().UTC().Format("20060102-150405")
	staging, err := os.MkdirTemp(s.dataDir, ".restore-staging-"+stamp+"-")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(staging)
		}
	}()
	foundDB := false
	var declared, written int64
	for _, entry := range reader.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		name := filepath.Clean(entry.Name)
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") || !(name == "navi.db" || strings.HasPrefix(filepath.ToSlash(name), "files/")) {
			return fmt.Errorf("备份包含非法文件")
		}
		declared += int64(entry.UncompressedSize64)
		if declared > maxRestoreExpanded {
			return fmt.Errorf("备份解压后过大")
		}
		target := filepath.Join(staging, name)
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
		// 压缩包里的 UncompressedSize64 可以伪造，这里按实际写出字节数再卡一次总量。
		copied, copyErr := io.Copy(file, io.LimitReader(source, maxRestoreExpanded-written+1))
		written += copied
		closeErr := file.Close()
		source.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if written > maxRestoreExpanded {
			return fmt.Errorf("备份解压后过大")
		}
		if name == "navi.db" {
			foundDB = true
		}
	}
	if !foundDB {
		return fmt.Errorf("备份缺少 navi.db")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(staging, "navi.db"))+"?_pragma=foreign_keys(1)")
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
	restored, err := openStore(staging, false)
	if err != nil {
		return err
	}
	if _, err = restored.db.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		restored.Close()
		return err
	}
	if err = restored.db.Close(); err != nil {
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
	removeStaleRestoreDirs(s.dataDir, filepath.Base(staging))
	backupDir := filepath.Join(s.dataDir, ".before-restore-"+stamp)
	if err = os.MkdirAll(backupDir, 0o750); err != nil {
		s.reopenCurrent()
		return err
	}
	stagingBase, backupBase := filepath.Base(staging), filepath.Base(backupDir)
	// 1) 当前数据移入恢复前副本（同一文件系统内 rename，挂载点安全）。
	entries, err := os.ReadDir(s.dataDir)
	if err != nil {
		s.reopenCurrent()
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == stagingBase || name == backupBase {
			continue
		}
		if err = os.Rename(filepath.Join(s.dataDir, name), filepath.Join(backupDir, name)); err != nil {
			s.rollbackRestore(backupDir, backupBase)
			return err
		}
	}
	// 2) 校验通过的暂存内容移入数据目录。
	entries, err = os.ReadDir(staging)
	if err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if err = os.Rename(filepath.Join(staging, name), filepath.Join(s.dataDir, name)); err != nil {
				break
			}
		}
	}
	if err == nil {
		err = os.Remove(staging)
	}
	if err != nil {
		_ = os.RemoveAll(staging)
		cleanup = false
		s.rollbackRestore(backupDir, backupBase)
		return err
	}
	cleanup = false
	if err = s.reopenCurrent(); err != nil {
		// 新库无法打开时回滚到恢复前的副本。
		_ = os.RemoveAll(staging)
		s.rollbackRestore(backupDir, backupBase)
		return fmt.Errorf("恢复后的数据库无法打开：%w", err)
	}
	return nil
}

// rollbackRestore 把恢复前副本放回数据目录；调用方必须已持有 s.mu。
func (s *Store) rollbackRestore(backupDir, backupBase string) {
	entries, err := os.ReadDir(s.dataDir)
	if err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if name == backupBase {
				continue
			}
			if name == "navi.db" || strings.HasPrefix(name, "navi.db-") || name == "files" || strings.HasPrefix(name, ".restore-staging-") {
				_ = os.RemoveAll(filepath.Join(s.dataDir, name))
			}
		}
	}
	backupEntries, err := os.ReadDir(backupDir)
	if err == nil {
		for _, entry := range backupEntries {
			_ = os.Rename(filepath.Join(backupDir, entry.Name()), filepath.Join(s.dataDir, entry.Name()))
		}
	}
	_ = os.RemoveAll(backupDir)
	_ = s.reopenCurrent()
}

// removeStaleRestoreDirs 清理上次恢复遗留的暂存/失败目录，并只保留最近两份恢复前副本
// （加上本次即将创建的副本，数据目录里最多保留三份 .before-restore-*）。
func removeStaleRestoreDirs(dataDir, keep string) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return
	}
	backups := []string{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == keep {
			continue
		}
		switch {
		case strings.HasPrefix(name, ".before-restore-"):
			backups = append(backups, name)
		case strings.HasPrefix(name, ".restore-staging-") || strings.HasPrefix(name, ".restore-failed-"):
			_ = os.RemoveAll(filepath.Join(dataDir, name))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(backups)))
	for index := 2; index < len(backups); index++ {
		_ = os.RemoveAll(filepath.Join(dataDir, backups[index]))
	}
}

// reopenCurrent 重新打开当前数据目录；失败时数据库标记为不可用。
func (s *Store) reopenCurrent() error {
	restored, err := openStore(s.dataDir, true)
	if err != nil {
		s.db = nil
		return err
	}
	s.db = restored.db
	return nil
}
