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

	"navi/internal/auth"
	"navi/internal/favicon"
)

// NewFetchToken 生成一次图标抓取的代号，用于识别过期请求。
func NewFetchToken() string {
	token, err := auth.RandomToken()
	if err != nil {
		return Now()
	}
	return token
}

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

// BeginFetch 登记一次图标抓取；后续写入必须携带同一代号，过期请求会被忽略。
func (s *Store) BeginFetch(ctx context.Context, linkID int64, token, url, iconKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// 同时校验网址与图标来源，用户在排队期间改动卡片时本次抓取自动作废。
	_, err := s.db.ExecContext(ctx, "UPDATE links SET fetch_state='pending',fetch_token=?,updated_at=? WHERE id=? AND url=? AND icon_key=?", token, Now(), linkID, url, iconKey)
	return err
}

// UpdateFetchedIcon 写入抓取结果，仅当代号仍然匹配时生效。
func (s *Store) UpdateFetchedIcon(ctx context.Context, linkID int64, token, title string, data []byte, contentType string) error {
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
		_, err = s.db.ExecContext(ctx, "UPDATE links SET title=CASE WHEN title=host THEN ? ELSE title END,icon_source=?,icon_key=?,fetch_state='done',fetch_token='',updated_at=? WHERE id=? AND fetch_token=?", title, source, hash, Now(), linkID, token)
	} else {
		_, err = s.db.ExecContext(ctx, "UPDATE links SET icon_source=?,icon_key=?,fetch_state='done',fetch_token='',updated_at=? WHERE id=? AND fetch_token=?", source, hash, Now(), linkID, token)
	}
	return err
}

// MarkFetchFailed 标记抓取失败，同样要求代号匹配，避免旧请求覆盖新状态。
// 自动抓取失败回退为字母图标；用户显式填写的图标地址（icon_source=url）保留，
// 仅标记失败状态，避免一次临时故障就永久丢掉配置。
func (s *Store) MarkFetchFailed(ctx context.Context, linkID int64, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "UPDATE links SET icon_key=CASE WHEN icon_source='url' THEN icon_key ELSE '' END,fetch_state='failed',fetch_token='',updated_at=? WHERE id=? AND fetch_token=?", Now(), linkID, token)
	return err
}

// MarkFetchSkipped 在关闭后台抓取时，把等待自动抓取的卡片直接落到可用状态。
// 只处理 icon_source=auto，不能动用户显式设置的图标地址。
func (s *Store) MarkFetchSkipped(ctx context.Context, linkID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "UPDATE links SET icon_source='letter',icon_key='',fetch_state='done',fetch_token='',updated_at=? WHERE id=? AND icon_source='auto' AND fetch_state='pending'", Now(), linkID)
	return err
}

// PendingFetchLinks 返回仍处于待抓取状态的卡片，供服务启动后继续未完成的抓取。
func (s *Store) PendingFetchLinks(ctx context.Context) ([]Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumns+" FROM links WHERE deleted_at='' AND fetch_state='pending' AND icon_source IN('auto','url') ORDER BY updated_at,id")
	if err != nil {
		return nil, err
	}
	return scanLinks(rows)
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
