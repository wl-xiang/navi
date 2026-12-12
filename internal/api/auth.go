package api

import (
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
	key := strings.ToLower(strings.TrimSpace(input.Username))
	s.loginMu.Lock()
	attempt := s.logins[key]
	if attempt != nil && time.Now().Before(attempt.LockedUntil) {
		s.loginMu.Unlock()
		errorResponse(w, http.StatusTooManyRequests, "locked", "尝试次数过多，请 5 分钟后再试")
		return
	}
	s.loginMu.Unlock()
	u, err := s.store.Authenticate(r.Context(), input.Username, input.Password)
	if err != nil {
		s.loginMu.Lock()
		attempt = s.logins[key]
		if attempt == nil {
			attempt = &loginAttempt{}
			s.logins[key] = attempt
		}
		attempt.Failures++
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
	var prefs store.Preferences
	if !decodeJSON(w, r, &prefs) {
		return
	}
	if view, ok := prefs["card_view"].(string); ok && view != "detail" && view != "compact" && view != "icon" {
		errorResponse(w, 400, "invalid", "卡片显示方式无效")
		return
	}
	if accent, ok := prefs["accent"].(string); ok {
		switch accent {
		case "blue", "violet", "green", "orange", "rose":
		default:
			errorResponse(w, 400, "invalid", "强调色无效")
			return
		}
	}
	if err := s.store.UpdatePreferences(r.Context(), u.ID, prefs); err != nil {
		writeError(w, err)
		return
	}
	u.Preferences = prefs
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
