package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"navi/internal/favicon"
)

func (s *Store) SaveIcon(ctx context.Context, data []byte, contentType string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveIcon(ctx, data, contentType)
}
func (s *Store) saveIcon(ctx context.Context, data []byte, contentType string) (string, error) {
	if contentType == "image/svg+xml" || bytesHasSVG(data) {
		clean, err := favicon.SanitizeSVG(data)
		if err != nil {
			return "", err
		}
		data = clean
		contentType = "image/svg+xml"
	}
	allowed := map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/x-icon": true, "image/vnd.microsoft.icon": true, "image/svg+xml": true}
	if !allowed[contentType] {
		return "", fmt.Errorf("不支持的图标类型")
	}
	if len(data) > 5*1024*1024 {
		return "", fmt.Errorf("图标过大")
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	_, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO icons(hash,content_type,size,data) VALUES(?,?,?,?)", hash, contentType, len(data), data)
	return hash, err
}
func bytesHasSVG(data []byte) bool {
	sample := string(data)
	if len(sample) > 512 {
		sample = sample[:512]
	}
	return strings.Contains(strings.ToLower(sample), "<svg")
}
func (s *Store) Icon(ctx context.Context, hash string) ([]byte, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(hash) != 64 {
		return nil, "", ErrNotFound
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return nil, "", ErrNotFound
	}
	var data []byte
	var kind string
	err := s.db.QueryRowContext(ctx, "SELECT data,content_type FROM icons WHERE hash=?", hash).Scan(&data, &kind)
	if err == sql.ErrNoRows {
		return nil, "", ErrNotFound
	}
	return data, kind, err
}
func (s *Store) UpdateFetchedIcon(ctx context.Context, linkID int64, title string, data []byte, contentType string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	hash := ""
	source := "letter"
	var err error
	if len(data) > 0 {
		hash, err = s.saveIcon(ctx, data, contentType)
		if err == nil {
			source = "auto"
		}
	}
	if title != "" {
		_, err = s.db.ExecContext(ctx, "UPDATE links SET title=CASE WHEN title=host THEN ? ELSE title END,icon_source=?,icon_key=?,fetch_state=?,updated_at=? WHERE id=?", title, source, hash, "done", Now(), linkID)
	} else {
		_, err = s.db.ExecContext(ctx, "UPDATE links SET icon_source=?,icon_key=?,fetch_state=?,updated_at=? WHERE id=?", source, hash, "done", Now(), linkID)
	}
	return err
}
func (s *Store) MarkFetchFailed(ctx context.Context, linkID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "UPDATE links SET icon_source='letter',icon_key='',fetch_state='failed',updated_at=? WHERE id=?", Now(), linkID)
	return err
}

func (s *Store) SaveFile(data []byte, contentType string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if contentType == "image/svg+xml" || bytesHasSVG(data) {
		clean, err := favicon.SanitizeSVG(data)
		if err != nil {
			return "", err
		}
		data = clean
		contentType = "image/svg+xml"
	}
	allowed := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp", "image/svg+xml": ".svg"}
	ext, ok := allowed[contentType]
	if !ok {
		return "", fmt.Errorf("只允许 PNG、JPEG、WebP、GIF 或 SVG 图片")
	}
	if len(data) == 0 || len(data) > 5*1024*1024 {
		return "", fmt.Errorf("图片不能为空且不能超过 5 MB")
	}
	sum := sha256.Sum256(data)
	key := hex.EncodeToString(sum[:]) + ext
	path := filepath.Join(s.dataDir, "files", key)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err = os.WriteFile(path, data, 0o600); err != nil {
			return "", err
		}
	}
	return key, nil
}
func (s *Store) File(key string) (string, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if key == "" || key != filepath.Base(key) {
		return "", "", ErrNotFound
	}
	ext := strings.ToLower(filepath.Ext(key))
	types := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml"}
	kind, ok := types[ext]
	if !ok {
		return "", "", ErrNotFound
	}
	path := filepath.Join(s.dataDir, "files", key)
	if info, err := os.Stat(path); err != nil || info.Size() > 5*1024*1024 {
		return "", "", ErrNotFound
	}
	return path, kind, nil
}
func DetectImage(data []byte) string {
	kind := http.DetectContentType(data)
	if bytesHasSVG(data) {
		return "image/svg+xml"
	}
	return kind
}
