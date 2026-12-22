package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"navi/internal/auth"
)

var ErrNotFound = errors.New("记录不存在")
var ErrConflict = errors.New("记录已存在")
var ErrForbidden = errors.New("没有权限")

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	var disabled, isDefault int
	var preferences string
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.Role, &disabled, &isDefault, &preferences, &u.CreatedAt)
	u.Disabled = disabled != 0
	u.PasswordIsDefault = isDefault != 0
	u.Preferences = ParsePreferences(preferences)
	return u, err
}

const userColumns = "id,username,display_name,role,disabled,password_is_default,preferences,created_at"
const userColumnsU = "u.id,u.username,u.display_name,u.role,u.disabled,u.password_is_default,u.preferences,u.created_at"

// HasUsers 判断是否已经初始化过账号；首次启动需要据此打印一次随机生成的管理员密码。
func (s *Store) HasUsers(ctx context.Context) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Store) EnsureDefaultAdmin(ctx context.Context, password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	admin, err := s.createUser(ctx, "admin", "", password, "admin", true)
	if err != nil {
		return err
	}
	var groupID int64
	if err = s.db.QueryRowContext(ctx, "SELECT id FROM groups WHERE user_id=? AND name='未分组'", admin.ID).Scan(&groupID); err != nil {
		return err
	}
	samples := []struct{ title, url, remark string }{
		{"百度", "https://www.baidu.com", "中文搜索"},
		{"微软Bing Search", "https://www.bing.com", "微软搜索"},
		{"Google Search", "https://www.google.com", "Google 搜索"},
	}
	for _, sample := range samples {
		info, parseErr := ParseLinkURLs(sample.url, "")
		if parseErr != nil {
			return parseErr
		}
		input := LinkInput{GroupID: groupID, Title: sample.title, Remark: sample.remark, Visibility: "private", IconSource: "title"}
		if _, err = s.insertLink(ctx, s.db, admin.ID, input, info); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) createUser(ctx context.Context, username, displayName, password, role string, isDefault bool) (User, error) {
	username = strings.TrimSpace(username)
	displayName = strings.TrimSpace(displayName)
	if len(username) < 2 || len(username) > 64 {
		return User{}, fmt.Errorf("用户名长度为 2 到 64 个字符")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return User{}, err
	}
	defaults, _ := json.Marshal(DefaultPreferences())
	result, err := s.db.ExecContext(ctx, "INSERT INTO users(username,display_name,password_hash,password_is_default,role,preferences) VALUES(?,?,?,?,?,?)", username, displayName, hash, boolInt(isDefault), role, string(defaults))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return User{}, ErrConflict
		}
		return User{}, err
	}
	id, _ := result.LastInsertId()
	_, err = s.db.ExecContext(ctx, "INSERT INTO groups(user_id,name,sort_key) VALUES(?,'未分组',9223372036854775807)", id)
	if err != nil {
		return User{}, err
	}
	return scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id=?", id))
}

func (s *Store) CreateUser(ctx context.Context, username, displayName, password string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createUser(ctx, username, displayName, password, "user", false)
}
func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return u, err
}
func (s *Store) UserByName(ctx context.Context, name string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE username=?", name))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return u, err
}

func (s *Store) Authenticate(ctx context.Context, username, password string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var hash string
	u, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE username=?", strings.TrimSpace(username)))
	if err != nil {
		_ = s.db.QueryRowContext(ctx, "SELECT password_hash FROM users LIMIT 1").Scan(&hash)
		if hash != "" {
			auth.VerifyPassword(hash, password)
		}
		return User{}, ErrForbidden
	}
	_ = s.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=?", u.ID).Scan(&hash)
	if u.Disabled || !auth.VerifyPassword(hash, password) {
		return User{}, ErrForbidden
	}
	return u, nil
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+userColumns+" FROM users ORDER BY username")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []User{}
	for rows.Next() {
		u, e := scanUser(rows)
		if e != nil {
			return nil, e
		}
		result = append(result, u)
	}
	return result, rows.Err()
}

// SearchUsers 只返回公开的用户信息，避免把偏好、角色等内部字段暴露给其他登录用户。
func (s *Store) SearchUsers(ctx context.Context, query string) ([]UserSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pattern := "%" + strings.TrimSpace(query) + "%"
	rows, err := s.db.QueryContext(ctx, "SELECT id,username,display_name FROM users WHERE disabled=0 AND (username LIKE ? OR display_name LIKE ?) ORDER BY username LIMIT 20", pattern, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []UserSummary{}
	for rows.Next() {
		var u UserSummary
		if e := rows.Scan(&u.ID, &u.Username, &u.DisplayName); e != nil {
			return nil, e
		}
		result = append(result, u)
	}
	return result, rows.Err()
}

func (s *Store) SetPassword(ctx context.Context, userID int64, password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE users SET password_hash=?,password_is_default=0 WHERE id=?", hash, userID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?", userID); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var hash string
	if err := s.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=?", userID).Scan(&hash); err != nil {
		return err
	}
	if !auth.VerifyPassword(hash, current) {
		return ErrForbidden
	}
	nextHash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE users SET password_hash=?,password_is_default=0 WHERE id=?", nextHash, userID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?", userID); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) UpdateProfile(ctx context.Context, userID int64, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(name) > 64 {
		return fmt.Errorf("昵称不能超过 64 个字符")
	}
	_, err := s.db.ExecContext(ctx, "UPDATE users SET display_name=? WHERE id=?", strings.TrimSpace(name), userID)
	return err
}

// UpdatePreferences 保存前先做一次完整校验与规范化，非法值不会落库。
func (s *Store) UpdatePreferences(ctx context.Context, userID int64, prefs map[string]any) (Preferences, error) {
	normalized, err := NormalizePreferences(prefs)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	if _, err = s.db.ExecContext(ctx, "UPDATE users SET preferences=? WHERE id=?", string(raw), userID); err != nil {
		return nil, err
	}
	return normalized, nil
}
func (s *Store) SetUserState(ctx context.Context, id int64, disabled *bool, newPassword string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if newPassword != "" {
		hash, err := auth.HashPassword(newPassword)
		if err != nil {
			return err
		}
		if _, err = s.db.ExecContext(ctx, "UPDATE users SET password_hash=?,password_is_default=0 WHERE id=?", hash, id); err != nil {
			return err
		}
	}
	if disabled != nil {
		if _, err := s.db.ExecContext(ctx, "UPDATE users SET disabled=? WHERE id=? AND role!='admin'", boolInt(*disabled), id); err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?", id)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, actorID, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if actorID == id {
		return fmt.Errorf("不能删除当前登录的管理员")
	}
	var role string
	err := s.db.QueryRowContext(ctx, "SELECT role FROM users WHERE id=?", id).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if role == "admin" {
		return fmt.Errorf("管理员账号不可删除")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM users WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CreateSession(ctx context.Context, userID int64, duration time.Duration, userAgent string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, err := auth.RandomToken()
	if err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO sessions(id,user_id,token_hash,expires_at,user_agent) VALUES(?,?,?,?,?)", token, userID, auth.HashToken(token), time.Now().Add(duration).UTC().Format(time.RFC3339), userAgent)
	return token, err
}
func (s *Store) SessionUser(ctx context.Context, token string, duration time.Duration) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var userID int64
	var expires time.Time
	var raw string
	err := s.db.QueryRowContext(ctx, "SELECT user_id,expires_at FROM sessions WHERE token_hash=?", auth.HashToken(token)).Scan(&userID, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	expires, err = time.Parse(time.RFC3339, raw)
	if err != nil || time.Now().After(expires) {
		_, _ = s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=?", auth.HashToken(token))
		return User{}, ErrNotFound
	}
	u, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id=?", userID))
	if err != nil || u.Disabled {
		_, _ = s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=?", auth.HashToken(token))
		return User{}, ErrNotFound
	}
	if time.Until(expires) < duration/2 {
		_, err = s.db.ExecContext(ctx, "UPDATE sessions SET expires_at=? WHERE token_hash=?", time.Now().Add(duration).UTC().Format(time.RFC3339), auth.HashToken(token))
	}
	return u, err
}
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash=?", auth.HashToken(token))
	return err
}
func (s *Store) CleanupSessions(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<?", time.Now().UTC().Format(time.RFC3339))
	return err
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
