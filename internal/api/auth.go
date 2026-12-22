package api

import (
	"net"
	"net/http"
	"strings"
	"time"

	"navi/internal/store"
)

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	http.SetCookie(w, &http.Cookie{Name: "navi_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure, MaxAge: maxAge, Expires: time.Now().Add(time.Duration(maxAge) * time.Second)})
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	// 按来源 IP + 用户名限流：同一账号被不同来源尝试时互不影响，也避免仅凭用户名就能把管理员锁死。
	key := clientIP(r) + "|" + strings.ToLower(strings.TrimSpace(input.Username))
	now := time.Now()
	s.loginMu.Lock()
	for k, item := range s.logins {
		if now.Sub(item.LastSeen) > 30*time.Minute && now.After(item.LockedUntil) {
			delete(s.logins, k)
		}
	}
	attempt := s.logins[key]
	if attempt == nil {
		attempt = &loginAttempt{}
		s.logins[key] = attempt
	}
	attempt.LastSeen = now
	if now.Before(attempt.LockedUntil) {
		s.loginMu.Unlock()
		errorResponse(w, http.StatusTooManyRequests, "locked", "尝试次数过多，请 5 分钟后再试")
		return
	}
	// 在锁内先计数再校验密码，并发请求无法绕过 5 次上限。
	attempt.Failures++
	s.loginMu.Unlock()
	u, err := s.store.Authenticate(r.Context(), input.Username, input.Password)
	if err != nil {
		s.loginMu.Lock()
		if attempt.Failures >= 5 {
			attempt.LockedUntil = time.Now().Add(5 * time.Minute)
			attempt.Failures = 0
		}
		s.loginMu.Unlock()
		errorResponse(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码错误")
		return
	}
	s.loginMu.Lock()
	delete(s.logins, key)
	s.loginMu.Unlock()
	token, err := s.store.CreateSession(r.Context(), u.ID, time.Duration(s.cfg.SessionHours)*time.Hour, r.UserAgent())
	if err != nil {
		writeError(w, err)
		return
	}
	setSessionCookie(w, r, token, s.cfg.SessionHours*3600)
	jsonResponse(w, http.StatusOK, u)
}

// clientIP 只信任连接对端地址，不读取可伪造的 X-Forwarded-For，避免通过伪造请求头绕过限流。
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(w, r); !ok {
		return
	}
	if cookie, err := r.Cookie("navi_session"); err == nil {
		_ = s.store.DeleteSession(r.Context(), cookie.Value)
	}
	setSessionCookie(w, r, "", -1)
	jsonResponse(w, http.StatusOK, map[string]bool{"ok": true})
}
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	jsonResponse(w, http.StatusOK, u)
}
func (s *Server) password(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := s.store.ChangePassword(r.Context(), u.ID, input.CurrentPassword, input.NewPassword); err != nil {
		writeError(w, err)
		return
	}
	setSessionCookie(w, r, "", -1)
	jsonResponse(w, http.StatusOK, map[string]bool{"relogin": true})
}
func (s *Server) preferences(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var payload map[string]any
	if !decodeJSON(w, r, &payload) {
		return
	}
	// 偏好按完整 schema 校验：缺失字段补默认值，未知字段和错误类型直接拒绝。
	normalized, err := store.NormalizePreferences(payload)
	if err != nil {
		errorResponse(w, 400, "invalid", err.Error())
		return
	}
	saved, err := s.store.UpdatePreferences(r.Context(), u.ID, normalized)
	if err != nil {
		writeError(w, err)
		return
	}
	u.Preferences = saved
	jsonResponse(w, http.StatusOK, u)
}
func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		DisplayName string `json:"display_name"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := s.store.UpdateProfile(r.Context(), u.ID, input.DisplayName); err != nil {
		writeError(w, err)
		return
	}
	u.DisplayName = strings.TrimSpace(input.DisplayName)
	jsonResponse(w, http.StatusOK, u)
}
func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r); !ok {
		return
	}
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, users)
}
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r); !ok {
		return
	}
	var input struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	u, err := s.store.CreateUser(r.Context(), input.Username, input.DisplayName, input.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 201, u)
}
func (s *Server) patchUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r); !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	var input struct {
		Password string `json:"password"`
		Disabled *bool  `json:"disabled"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err = s.store.SetUserState(r.Context(), id, input.Disabled, input.Password); err != nil {
		writeError(w, err)
		return
	}
	u, err := s.store.UserByID(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, u)
}
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.admin(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	if err = s.store.DeleteUser(r.Context(), admin.ID, id); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) searchUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(w, r); !ok {
		return
	}
	users, err := s.store.SearchUsers(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, users)
}
