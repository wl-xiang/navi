package api

import (
	"context"
	"net/http"

	"navi/internal/store"
)

func (s *Server) publicLinks(w http.ResponseWriter, r *http.Request) {
	data, err := s.store.PublicLinks(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, data)
}
func (s *Server) publicVisit(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	if err = s.store.VisitPublicLink(r.Context(), id); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) groups(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	owned, shared, err := s.store.Groups(r.Context(), u.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]any{"owned": owned, "shared": shared})
}
func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		Name     string `json:"name"`
		ParentID int64  `json:"parent_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	g, err := s.store.CreateGroup(r.Context(), u.ID, input.Name, input.ParentID)
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 201, g)
}
func (s *Server) patchGroup(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	var input store.GroupPatch
	if !decodeJSON(w, r, &input) {
		return
	}
	g, err := s.store.UpdateGroup(r.Context(), u.ID, id, input)
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, g)
}
func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	move := r.URL.Query().Get("move_links") != "false"
	if err = s.store.DeleteGroup(r.Context(), u.ID, id, move); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) orderGroups(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		ParentID int64   `json:"parent_id"`
		IDs      []int64 `json:"ids"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := s.store.OrderGroups(r.Context(), u.ID, input.ParentID, input.IDs); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) members(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	members, err := s.store.Members(r.Context(), u.ID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, members)
}
func (s *Server) replaceMembers(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	var input struct {
		UserIDs []int64 `json:"user_ids"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err = s.store.ReplaceMembers(r.Context(), u.ID, id, input.UserIDs); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) links(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	links, err := s.store.Links(r.Context(), u.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, links)
}
func (s *Server) createLink(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input store.LinkInput
	if !decodeJSON(w, r, &input) {
		return
	}
	link, duplicates, err := s.store.CreateLink(r.Context(), u.ID, input)
	if err != nil {
		writeError(w, err)
		return
	}
	s.queueFetch(link)
	jsonResponse(w, 201, map[string]any{"link": link, "duplicates": duplicates})
}
func (s *Server) batchLinks(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		GroupID    int64    `json:"group_id"`
		Visibility string   `json:"visibility"`
		URLs       []string `json:"urls"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	links, err := s.store.BatchCreate(r.Context(), u.ID, input.GroupID, input.Visibility, input.URLs)
	if err != nil {
		writeError(w, err)
		return
	}
	for _, link := range links {
		s.queueFetch(link)
	}
	jsonResponse(w, 201, links)
}
func (s *Server) patchLink(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	var input store.LinkPatch
	if !decodeJSON(w, r, &input) {
		return
	}
	link, err := s.store.UpdateLink(r.Context(), u.ID, id, input)
	if err != nil {
		writeError(w, err)
		return
	}
	s.queueFetch(link)
	jsonResponse(w, 200, link)
}
func (s *Server) deleteLink(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	if err = s.store.DeleteLink(r.Context(), u.ID, id); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) batchUpdate(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		IDs        []int64 `json:"ids"`
		GroupID    *int64  `json:"group_id"`
		Visibility *string `json:"visibility"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := s.store.BatchUpdate(r.Context(), u.ID, input.IDs, input.GroupID, input.Visibility); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) batchDelete(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		IDs []int64 `json:"ids"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := s.store.BatchDelete(r.Context(), u.ID, input.IDs); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) orderLinks(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	var input struct {
		IDs []int64 `json:"ids"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err = s.store.OrderLinks(r.Context(), u.ID, id, input.IDs); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) visit(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	if err = s.store.VisitLink(r.Context(), u.ID, id); err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) saveShared(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, store.ErrNotFound)
		return
	}
	var input struct {
		GroupID int64 `json:"group_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	link, err := s.store.SaveSharedLink(r.Context(), u.ID, id, input.GroupID)
	if err != nil {
		writeError(w, err)
		return
	}
	s.queueFetch(link)
	jsonResponse(w, 201, link)
}
func (s *Server) checkLinks(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	s.checkMu.Lock()
	if status := s.checks[u.ID]; status != nil && status.Running {
		s.checkMu.Unlock()
		jsonResponse(w, 202, status)
		return
	}
	status := &CheckStatus{Running: true}
	s.checks[u.ID] = status
	s.checkMu.Unlock()
	go func() {
		total, failed, _ := store.CheckLinks(context.Background(), s.store, u.ID, nil)
		s.checkMu.Lock()
		status.Total = total
		status.Failed = failed
		status.Running = false
		status.CompletedAt = store.Now()
		s.checkMu.Unlock()
	}()
	jsonResponse(w, 202, status)
}
func (s *Server) checkStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	s.checkMu.Lock()
	status := s.checks[u.ID]
	if status == nil {
		status = &CheckStatus{}
	}
	copy := *status
	s.checkMu.Unlock()
	jsonResponse(w, 200, copy)
}
func (s *Server) trash(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	items, err := s.store.Trash(r.Context(), u.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	jsonResponse(w, 200, items)
}
func (s *Server) restoreTrash(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		IDs  []int64 `json:"ids"`
		Kind string  `json:"kind"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	for _, id := range input.IDs {
		if err := s.store.RestoreTrash(r.Context(), u.ID, id, input.Kind); err != nil {
			writeError(w, err)
			return
		}
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
func (s *Server) purgeTrash(w http.ResponseWriter, r *http.Request) {
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}
	var input struct {
		IDs  []int64 `json:"ids"`
		Kind string  `json:"kind"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	for _, id := range input.IDs {
		if err := s.store.PurgeTrash(r.Context(), u.ID, id, input.Kind); err != nil {
			writeError(w, err)
			return
		}
	}
	jsonResponse(w, 200, map[string]bool{"ok": true})
}
