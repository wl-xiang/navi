package api

import (
	"io"
	"net/http"
	"os"
	"strings"

	"navi/internal/iconlib"
	"navi/internal/store"
)

func (s *Server) iconManifest(w http.ResponseWriter, _ *http.Request) {
	jsonResponse(w, 200, iconlib.Manifest())
}
func (s *Server) libraryIcon(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(r.PathValue("id"), ".svg")
	for _, item := range iconlib.Manifest() {
		if item.ID != id {
			continue
		}
		data, err := iconlib.SVG(id)
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		_, _ = w.Write(data)
		return
	}
	writeError(w, store.ErrNotFound)
}
func (s *Server) icon(w http.ResponseWriter, r *http.Request) {
	data, kind, err := s.store.Icon(r.Context(), r.PathValue("hash"))
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}
func (s *Server) uploadLinkIcon(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	// 先确认卡片归属，再保存文件，避免失败请求留下无引用图标。
	if _, err = s.store.Link(r.Context(), u.ID, id); err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	if !requestLimit(w, r, 6*1024*1024) {
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		errorResponse(w, 400, "file", "请选择图标文件")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 5*1024*1024+1))
	if err != nil {
		writeError(w, err)
		return
	}
	hash, err := s.store.SaveIcon(r.Context(), data, store.DetectImage(data))
	if err != nil {
		writeError(w, err)
		return
	}
	link, err := s.store.UpdateLink(r.Context(), u.ID, id, store.LinkPatch{IconSource: ptr("upload"), IconKey: &hash})
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, link)
}
func (s *Server) uploadFile(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(w, r); !ok {
		return
	}
	if !requestLimit(w, r, 6*1024*1024) {
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		errorResponse(w, 400, "file", "请选择图片")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 5*1024*1024+1))
	if err != nil {
		writeError(w, err)
		return
	}
	key, err := s.store.SaveFile(data, store.DetectImage(data))
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 201, map[string]string{"key": key, "url": "/files/" + key})
}
func (s *Server) downloadFile(w http.ResponseWriter, r *http.Request) {
	path, kind, err := s.store.File(r.PathValue("key"))
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if kind == "image/svg+xml" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
	}
	http.ServeFile(w, r, path)
}
func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(w, r); !ok {
		return
	}
	settings, err := s.store.Settings(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, settings)
}
func (s *Server) publicSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.Settings(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, settings)
}
func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r); !ok {
		return
	}
	var input store.SiteSettings
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := s.store.UpdateSettings(r.Context(), input); err != nil {
		if err == store.ErrConflict {
			errorResponse(w, 400, "invalid", "网站名称不能为空且不能超过 100 字，网站说明不能超过 200 字")
			return
		}
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, input)
}
func (s *Server) importLinks(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	if !requestLimit(w, r, 21*1024*1024) {
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		errorResponse(w, 400, "file", "请选择书签 HTML 或 navi JSON 文件")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 20*1024*1024+1))
	if err != nil {
		writeError(w, err)
		return
	}
	result, err := s.store.Import(r.Context(), u.ID, data)
	if err != nil {
		writeError(w, err)
		return
	}
	links, err := s.store.Links(r.Context(), u.ID)
	if err == nil {
		for _, link := range links {
			if link.FetchState == "pending" {
				s.queueFetch(link)
			}
		}
	}
	jsonResponse(w, 200, result)
}
func (s *Server) exportJSON(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	data, err := s.store.ExportJSON(r.Context(), u.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	downloadName(w, "navi-export.json")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(data)
}
func (s *Server) exportHTML(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	data, err := s.store.ExportHTML(r.Context(), u.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	downloadName(w, "navi-bookmarks.html")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}
func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.admin(w, r); !ok {
		return
	}
	// 先写到临时文件再回传，避免大站点把整个备份读进内存，也能在出错时返回错误。
	temp, err := os.CreateTemp("", "navi-backup-*.zip")
	if err != nil {
		writeError(w, err)
		return
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err = s.store.BackupTo(r.Context(), temp); err != nil {
		writeError(w, err)
		return
	}
	if _, err = temp.Seek(0, io.SeekStart); err != nil {
		writeError(w, err)
		return
	}
	downloadName(w, "navi-backup.zip")
	w.Header().Set("Content-Type", "application/zip")
	_, _ = io.Copy(w, temp)
}
func (s *Server) restore(w http.ResponseWriter, r *http.Request) {
	u, ok := s.admin(w, r)
	if !ok {
		return
	}
	if !requestLimit(w, r, 513*1024*1024) {
		return
	}
	password := r.FormValue("password")
	if _, authErr := s.store.Authenticate(r.Context(), u.Username, password); authErr != nil {
		errorResponse(w, 403, "password", "管理员密码错误")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		errorResponse(w, 400, "file", "请选择备份文件")
		return
	}
	defer file.Close()
	// 备份先落到磁盘再恢复，避免大文件占用内存。
	temp, err := os.CreateTemp("", "navi-restore-*.zip")
	if err != nil {
		writeError(w, err)
		return
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	written, copyErr := io.Copy(temp, io.LimitReader(file, 512*1024*1024+1))
	closeErr := temp.Close()
	if copyErr != nil {
		writeError(w, copyErr)
		return
	}
	if closeErr != nil {
		writeError(w, closeErr)
		return
	}
	if written > 512*1024*1024 {
		errorResponse(w, http.StatusRequestEntityTooLarge, "too_large", "备份文件过大")
		return
	}
	if restoreErr := s.store.RestoreFile(r.Context(), tempPath); restoreErr != nil {
		writeError(w, restoreErr)
		return
	}
	setSessionCookie(w, r, "", -1)
	jsonResponse(w, 200, map[string]bool{"relogin": true})
}
func ptr[T any](value T) *T { return &value }
