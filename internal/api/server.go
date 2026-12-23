package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"navi/internal/config"
	"navi/internal/favicon"
	"navi/internal/store"
	webassets "navi/internal/web"
)

type Server struct {
	store    *store.Store
	cfg      config.Config
	fetcher  *favicon.Fetcher
	mux      *http.ServeMux
	fetchSem chan struct{}
	fetchMu  sync.Mutex
	fetching map[int64]string
	loginMu  sync.Mutex
	logins   map[string]*loginAttempt
	checkMu  sync.Mutex
	checks   map[int64]*CheckStatus
}
type loginAttempt struct {
	Failures    int
	LockedUntil time.Time
	LastSeen    time.Time
}
type CheckStatus struct {
	Running     bool   `json:"running"`
	Total       int    `json:"total"`
	Failed      int    `json:"failed"`
	CompletedAt string `json:"completed_at"`
}

func NewServer(s *store.Store, cfg config.Config) http.Handler {
	server := &Server{store: s, cfg: cfg, fetcher: favicon.NewFetcher(), mux: http.NewServeMux(), fetchSem: make(chan struct{}, 4), fetching: map[int64]string{}, logins: map[string]*loginAttempt{}, checks: map[int64]*CheckStatus{}}
	server.routes()
	go server.resumePendingFetches()
	return server.recoverMiddleware(server.availableMiddleware(server.originMiddleware(server.mux)))
}
func (s *Server) routes() {
	s.mux.Handle("GET /healthz", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, http.StatusOK, map[string]string{"status": "ok"})
	}))
	s.mux.HandleFunc("GET /api/public/settings", s.publicSettings)
	s.mux.HandleFunc("GET /api/public/links", s.publicLinks)
	s.mux.HandleFunc("POST /api/public/links/{id}/visit", s.publicVisit)
	s.mux.HandleFunc("POST /api/auth/login", s.login)
	s.mux.HandleFunc("POST /api/auth/logout", s.logout)
	s.mux.HandleFunc("GET /api/auth/me", s.me)
	s.mux.HandleFunc("PUT /api/auth/password", s.password)
	s.mux.HandleFunc("PUT /api/auth/preferences", s.preferences)
	s.mux.HandleFunc("PUT /api/auth/profile", s.profile)
	s.mux.HandleFunc("GET /api/users", s.users)
	s.mux.HandleFunc("POST /api/users", s.createUser)
	s.mux.HandleFunc("DELETE /api/users/{id}", s.deleteUser)
	s.mux.HandleFunc("PATCH /api/users/{id}", s.patchUser)
	s.mux.HandleFunc("GET /api/users/search", s.searchUsers)
	s.mux.HandleFunc("GET /api/groups", s.groups)
	s.mux.HandleFunc("POST /api/groups", s.createGroup)
	s.mux.HandleFunc("PATCH /api/groups/{id}", s.patchGroup)
	s.mux.HandleFunc("DELETE /api/groups/{id}", s.deleteGroup)
	s.mux.HandleFunc("PUT /api/groups/order", s.orderGroups)
	s.mux.HandleFunc("GET /api/groups/{id}/members", s.members)
	s.mux.HandleFunc("PUT /api/groups/{id}/members", s.replaceMembers)
	s.mux.HandleFunc("PUT /api/groups/{id}/links/order", s.orderLinks)
	s.mux.HandleFunc("GET /api/links", s.links)
	s.mux.HandleFunc("POST /api/links", s.createLink)
	s.mux.HandleFunc("POST /api/links/batch", s.batchLinks)
	s.mux.HandleFunc("PATCH /api/links/{id}", s.patchLink)
	s.mux.HandleFunc("DELETE /api/links/{id}", s.deleteLink)
	s.mux.HandleFunc("POST /api/links/move", s.moveLink)
	s.mux.HandleFunc("POST /api/links/batch-update", s.batchUpdate)
	s.mux.HandleFunc("POST /api/links/batch-delete", s.batchDelete)
	s.mux.HandleFunc("POST /api/links/save-batch", s.saveSharedBatch)
	s.mux.HandleFunc("POST /api/links/{id}/visit", s.visit)
	s.mux.HandleFunc("POST /api/links/{id}/save", s.saveShared)
	s.mux.HandleFunc("PUT /api/links/{id}/favorite", s.favoriteLink)
	s.mux.HandleFunc("POST /api/links/{id}/icon", s.uploadLinkIcon)
	s.mux.HandleFunc("POST /api/links/probe", s.probeLinks)
	s.mux.HandleFunc("POST /api/links/check", s.checkLinks)
	s.mux.HandleFunc("GET /api/links/check/status", s.checkStatus)
	s.mux.HandleFunc("POST /api/links/import", s.importLinks)
	s.mux.HandleFunc("GET /api/links/export", s.exportJSON)
	s.mux.HandleFunc("GET /api/links/export.html", s.exportHTML)
	s.mux.HandleFunc("GET /api/icons/library", s.iconManifest)
	s.mux.HandleFunc("GET /api/icons/library/{id}", s.libraryIcon)
	s.mux.HandleFunc("GET /api/icons/{hash}", s.icon)
	s.mux.HandleFunc("GET /api/trash", s.trash)
	s.mux.HandleFunc("POST /api/trash/restore", s.restoreTrash)
	s.mux.HandleFunc("DELETE /api/trash", s.purgeTrash)
	s.mux.HandleFunc("GET /api/settings", s.settings)
	s.mux.HandleFunc("PUT /api/settings", s.updateSettings)
	s.mux.HandleFunc("POST /api/files", s.uploadFile)
	s.mux.HandleFunc("GET /files/{key}", s.downloadFile)
	s.mux.HandleFunc("POST /api/backup", s.backup)
	s.mux.HandleFunc("POST /api/restore", s.restore)
	// 未匹配的 /api/ 路径返回 JSON 404，避免落到前端页面把 HTML 当 JSON 解析。
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		errorResponse(w, http.StatusNotFound, "not_found", "接口不存在")
	})
	s.mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/favicon.svg", http.StatusMovedPermanently)
	})
	s.mux.Handle("/", webassets.Handler())
}
func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("请求处理异常", "error", recovered, "stack", debug.Stack())
				errorResponse(w, http.StatusInternalServerError, "internal", "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// availableMiddleware 在数据库恢复期间直接拒绝请求，避免访问已经关闭的连接。
func (s *Server) availableMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.store.Available() {
			errorResponse(w, http.StatusServiceUnavailable, "unavailable", "数据正在恢复，请稍后重试")
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (s *Server) originMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			origin := r.Header.Get("Origin")
			if origin != "" {
				parsed, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(parsed.Host, r.Host) {
					errorResponse(w, http.StatusForbidden, "origin", "请求来源不受信任")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
func jsonResponse(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func errorResponse(w http.ResponseWriter, status int, code, message string) {
	jsonResponse(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 20*1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		errorResponse(w, http.StatusBadRequest, "invalid_json", "请求内容无效")
		return false
	}
	return true
}
func pathID(r *http.Request) (int64, error) { return strconv.ParseInt(r.PathValue("id"), 10, 64) }
func (s *Server) currentUser(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	cookie, err := r.Cookie("navi_session")
	if err != nil {
		errorResponse(w, http.StatusUnauthorized, "unauthorized", "请先登录")
		return store.User{}, false
	}
	u, err := s.store.SessionUser(r.Context(), cookie.Value, time.Duration(s.cfg.SessionHours)*time.Hour)
	if err != nil {
		errorResponse(w, http.StatusUnauthorized, "unauthorized", "登录已过期，请重新登录")
		return store.User{}, false
	}
	setSessionCookie(w, r, cookie.Value, s.cfg.SessionHours*3600)
	return u, true
}
func (s *Server) admin(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return u, false
	}
	if u.Role != "admin" {
		errorResponse(w, http.StatusForbidden, "forbidden", "仅管理员可操作")
		return u, false
	}
	return u, true
}
func writeError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	code := "invalid"
	switch {
	case errors.Is(err, store.ErrNotFound):
		status = 404
		code = "not_found"
	case errors.Is(err, store.ErrForbidden):
		status = 403
		code = "forbidden"
	case errors.Is(err, store.ErrConflict):
		status = 409
		code = "conflict"
	}
	errorResponse(w, status, code, err.Error())
}
func requestLimit(w http.ResponseWriter, r *http.Request, max int64) bool {
	if r.ContentLength > max {
		errorResponse(w, http.StatusRequestEntityTooLarge, "too_large", "上传文件过大")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, max)
	return true
}

// afterWrite 处理卡片写入后的图标状态：关闭自动抓取时直接落到可用状态，否则排队抓取。
func (s *Server) afterWrite(ctx context.Context, userID int64, link store.Link) store.Link {
	if link.IconSource != "auto" && link.IconSource != "url" {
		return link
	}
	if link.IconSource == "auto" && !s.cfg.IconFetch {
		if err := s.store.MarkFetchSkipped(ctx, link.ID); err == nil {
			if updated, err := s.store.Link(ctx, userID, link.ID); err == nil {
				return updated
			}
		}
		return link
	}
	s.queueFetch(link)
	return link
}

// resumePendingFetches 在服务启动后继续上次进程退出前未完成的图标抓取，
// 否则「抓取中」的卡片会一直停在 pending 状态。
func (s *Server) resumePendingFetches() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	links, err := s.store.PendingFetchLinks(ctx)
	if err != nil {
		return
	}
	for _, link := range links {
		if link.IconSource == "auto" && !s.cfg.IconFetch {
			continue
		}
		s.queueFetch(link)
	}
}

// queueFetch 排队抓取图标；每次抓取带独立代号，过期响应不会覆盖更新的结果。
// 同一张卡片、同一抓取目标只保留一个在途任务，避免重复写盘与 goroutine 堆积。
func (s *Server) queueFetch(link store.Link) {
	if link.IconSource != "auto" && link.IconSource != "url" {
		return
	}
	if link.IconSource == "auto" && !s.cfg.IconFetch {
		return
	}
	taskCtx, allowed := s.store.BeginTask()
	if !allowed {
		return
	}
	signature := link.IconSource + "|" + link.URL + "|" + link.IconKey
	s.fetchMu.Lock()
	if s.fetching[link.ID] == signature {
		s.fetchMu.Unlock()
		s.store.EndTask()
		return
	}
	s.fetching[link.ID] = signature
	s.fetchMu.Unlock()
	go func() {
		defer s.store.EndTask()
		defer func() {
			s.fetchMu.Lock()
			if s.fetching[link.ID] == signature {
				delete(s.fetching, link.ID)
			}
			s.fetchMu.Unlock()
		}()
		select {
		case s.fetchSem <- struct{}{}:
		case <-taskCtx.Done():
			return
		}
		defer func() { <-s.fetchSem }()
		token := store.NewFetchToken()
		if err := s.store.BeginFetch(taskCtx, link.ID, token, link.URL, link.IconKey); err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(taskCtx, 10*time.Second)
		defer cancel()
		if link.IconSource == "url" {
			data, kind, err := s.fetcher.DownloadIcon(ctx, link.IconKey)
			if err != nil {
				_ = s.store.MarkFetchFailed(context.Background(), link.ID, token)
				return
			}
			_ = s.store.UpdateFetchedIcon(context.Background(), link.ID, token, "", data, kind)
			return
		}
		result, err := s.fetcher.Fetch(ctx, link.URL)
		if err != nil {
			_ = s.store.MarkFetchFailed(context.Background(), link.ID, token)
			return
		}
		_ = s.store.UpdateFetchedIcon(context.Background(), link.ID, token, result.Title, result.Data, result.ContentType)
	}()
}
func downloadName(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", name))
}
