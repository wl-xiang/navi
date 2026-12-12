package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

const linkColumns = "id,user_id,group_id,title,url,alt_url,origin,host,domain,remark,visibility,icon_source,icon_key,fetch_state,click_count,last_opened_at,check_state,checked_at,deleted_at,sort_key,created_at,updated_at"
const linkColumnsL = "l.id,l.user_id,l.group_id,l.title,l.url,l.alt_url,l.origin,l.host,l.domain,l.remark,l.visibility,l.icon_source,l.icon_key,l.fetch_state,l.click_count,l.last_opened_at,l.check_state,l.checked_at,l.deleted_at,l.sort_key,l.created_at,l.updated_at"

func scanLink(row interface{ Scan(...any) error }) (Link, error) {
	var l Link
	err := row.Scan(&l.ID, &l.UserID, &l.GroupID, &l.Title, &l.URL, &l.AltURL, &l.Origin, &l.Host, &l.Domain, &l.Remark, &l.Visibility, &l.IconSource, &l.IconKey, &l.FetchState, &l.ClickCount, &l.LastOpenedAt, &l.CheckState, &l.CheckedAt, &l.DeletedAt, &l.SortKey, &l.CreatedAt, &l.UpdatedAt)
	l.Port = effectivePort(l.URL)
	l.IconURL = iconURL(l)
	return l, err
}
func iconURL(l Link) string {
	if l.IconSource == "library" && strings.HasPrefix(l.IconKey, "lib:") {
		return "/api/icons/library/" + strings.TrimPrefix(l.IconKey, "lib:") + ".svg"
	}
	if l.IconKey != "" && (l.IconSource == "upload" || l.IconSource == "auto" || l.IconSource == "url") {
		return "/api/icons/" + l.IconKey
	}
	return ""
}
func scanLinks(rows *sql.Rows) ([]Link, error) {
	defer rows.Close()
	result := []Link{}
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, l)
	}
	return result, rows.Err()
}
func (s *Store) Links(ctx context.Context, userID int64) ([]Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumns+" FROM links WHERE user_id=? AND deleted_at='' ORDER BY group_id,sort_key,id", userID)
	if err != nil {
		return nil, err
	}
	return scanLinks(rows)
}
func (s *Store) Link(ctx context.Context, userID, id int64) (Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ownedLink(ctx, userID, id)
}
func (s *Store) ownedLink(ctx context.Context, userID, id int64) (Link, error) {
	l, err := scanLink(s.db.QueryRowContext(ctx, "SELECT "+linkColumns+" FROM links WHERE user_id=? AND id=? AND deleted_at=''", userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

func validateVisibility(v string) error {
	if v == "" {
		return nil
	}
	if v != "private" && v != "grouped" && v != "public" {
		return fmt.Errorf("可见范围无效")
	}
	return nil
}
func (s *Store) prepareLink(ctx context.Context, userID int64, input LinkInput) (LinkInput, URLInfo, error) {
	info, err := ParseLinkURLs(input.URL, input.AltURL)
	if err != nil {
		return input, info, err
	}
	g, err := s.groupOwned(ctx, input.GroupID, userID)
	if err != nil {
		return input, info, fmt.Errorf("目标分组不存在")
	}
	if input.Visibility == "" {
		input.Visibility = "private"
	}
	if err = validateVisibility(input.Visibility); err != nil {
		return input, info, err
	}
	if g.Name == "未分组" && input.Visibility == "grouped" {
		return input, info, fmt.Errorf("未分组中的卡片不能设为分组可见")
	}
	input.URL = info.URL
	input.AltURL = info.AltURL
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		input.Title = info.Host
	}
	if len([]rune(input.Title)) > 200 {
		return input, info, fmt.Errorf("标题不能超过 200 个字符")
	}
	if len([]rune(input.Remark)) > 2000 {
		return input, info, fmt.Errorf("备注不能超过 2000 个字符")
	}
	if input.IconSource == "" {
		input.IconSource = "auto"
	}
	switch input.IconSource {
	case "auto", "library", "upload", "url", "letter", "title":
	default:
		return input, info, fmt.Errorf("图标来源无效")
	}
	if input.IconSource == "library" && !strings.HasPrefix(input.IconKey, "lib:") {
		return input, info, fmt.Errorf("内置图标标识无效")
	}
	return input, info, nil
}

func (s *Store) CreateLink(ctx context.Context, userID int64, input LinkInput) (Link, []Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	input, info, err := s.prepareLink(ctx, userID, input)
	if err != nil {
		return Link{}, nil, err
	}
	duplicates, err := s.duplicates(ctx, userID, input.URL, 0)
	if err != nil {
		return Link{}, nil, err
	}
	l, err := s.insertLink(ctx, s.db, userID, input, info)
	return l, duplicates, err
}
func (s *Store) insertLink(ctx context.Context, q interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID int64, input LinkInput, info URLInfo) (Link, error) {
	var max sql.NullInt64
	if err := q.QueryRowContext(ctx, "SELECT max(sort_key) FROM links WHERE user_id=? AND group_id=? AND deleted_at=''", userID, input.GroupID).Scan(&max); err != nil {
		return Link{}, err
	}
	sortKey := int64(1024)
	if max.Valid {
		sortKey = max.Int64 + 1024
	}
	state := "done"
	if input.IconSource == "auto" || input.IconSource == "url" {
		state = "pending"
	}
	now := Now()
	result, err := q.ExecContext(ctx, "INSERT INTO links(user_id,group_id,title,url,alt_url,origin,host,domain,remark,visibility,icon_source,icon_key,fetch_state,sort_key,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)", userID, input.GroupID, input.Title, info.URL, info.AltURL, info.Origin, info.Host, info.Domain, input.Remark, input.Visibility, input.IconSource, input.IconKey, state, sortKey, now, now)
	if err != nil {
		return Link{}, err
	}
	id, _ := result.LastInsertId()
	return scanLink(q.QueryRowContext(ctx, "SELECT "+linkColumns+" FROM links WHERE id=?", id))
}
func (s *Store) duplicates(ctx context.Context, userID int64, url string, exclude int64) ([]Link, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumns+" FROM links WHERE user_id=? AND url=? AND id!=? AND deleted_at='' ORDER BY sort_key", userID, url, exclude)
	if err != nil {
		return nil, err
	}
	links, err := scanLinks(rows)
	for i := range links {
		var name string
		_ = s.db.QueryRowContext(ctx, "SELECT name FROM groups WHERE id=?", links[i].GroupID).Scan(&name)
		links[i].GroupName = name
	}
	return links, err
}

type LinkPatch struct {
	GroupID    *int64  `json:"group_id"`
	Title      *string `json:"title"`
	URL        *string `json:"url"`
	AltURL     *string `json:"alt_url"`
	Remark     *string `json:"remark"`
	Visibility *string `json:"visibility"`
	IconSource *string `json:"icon_source"`
	IconKey    *string `json:"icon_key"`
}

func (s *Store) UpdateLink(ctx context.Context, userID, id int64, p LinkPatch) (Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.ownedLink(ctx, userID, id)
	if err != nil {
		return Link{}, err
	}
	input := LinkInput{GroupID: old.GroupID, Title: old.Title, URL: old.URL, AltURL: old.AltURL, Remark: old.Remark, Visibility: old.Visibility, IconSource: old.IconSource, IconKey: old.IconKey}
	if p.GroupID != nil {
		input.GroupID = *p.GroupID
	}
	if p.Title != nil {
		input.Title = *p.Title
	}
	if p.URL != nil {
		input.URL = *p.URL
	}
	if p.AltURL != nil {
		input.AltURL = *p.AltURL
	}
	if p.Remark != nil {
		input.Remark = *p.Remark
	}
	if p.Visibility != nil {
		input.Visibility = *p.Visibility
	}
	if p.IconSource != nil {
		input.IconSource = *p.IconSource
	}
	if p.IconKey != nil {
		input.IconKey = *p.IconKey
	}
	input, info, err := s.prepareLink(ctx, userID, input)
	if err != nil {
		return Link{}, err
	}
	state := old.FetchState
	if input.IconSource != "auto" && input.IconSource != "url" {
		state = "done"
	} else if input.URL != old.URL || input.IconSource != old.IconSource || input.IconKey != old.IconKey || state == "failed" {
		state = "pending"
	}
	sortKey := old.SortKey
	if input.GroupID != old.GroupID {
		var max sql.NullInt64
		_ = s.db.QueryRowContext(ctx, "SELECT max(sort_key) FROM links WHERE user_id=? AND group_id=? AND deleted_at=''", userID, input.GroupID).Scan(&max)
		sortKey = 1024
		if max.Valid {
			sortKey = max.Int64 + 1024
		}
	}
	_, err = s.db.ExecContext(ctx, "UPDATE links SET group_id=?,title=?,url=?,alt_url=?,origin=?,host=?,domain=?,remark=?,visibility=?,icon_source=?,icon_key=?,fetch_state=?,sort_key=?,updated_at=? WHERE id=? AND user_id=?", input.GroupID, input.Title, info.URL, info.AltURL, info.Origin, info.Host, info.Domain, input.Remark, input.Visibility, input.IconSource, input.IconKey, state, sortKey, Now(), id, userID)
	if err != nil {
		return Link{}, err
	}
	return s.ownedLink(ctx, userID, id)
}
func (s *Store) DeleteLink(ctx context.Context, userID, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	result, err := s.db.ExecContext(ctx, "UPDATE links SET deleted_at=?,updated_at=? WHERE id=? AND user_id=? AND deleted_at=''", Now(), Now(), id, userID)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		return ErrNotFound
	}
	return nil
}
func (s *Store) RestoreLink(ctx context.Context, userID, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "UPDATE links SET deleted_at='',updated_at=? WHERE id=? AND user_id=?", Now(), id, userID)
	return err
}

func (s *Store) BatchCreate(ctx context.Context, userID int64, groupID int64, visibility string, urls []string) ([]Link, error) {
	if len(urls) < 1 || len(urls) > 50 {
		return nil, fmt.Errorf("一次添加 1 到 50 个网址")
	}
	inputs := make([]LinkInput, len(urls))
	infos := make([]URLInfo, len(urls))
	for i, raw := range urls {
		inputs[i] = LinkInput{GroupID: groupID, URL: raw, Visibility: visibility}
		input, info, err := s.prepareLink(ctx, userID, inputs[i])
		if err != nil {
			return nil, fmt.Errorf("第 %d 行：%w", i+1, err)
		}
		inputs[i] = input
		infos[i] = info
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	result := []Link{}
	for i := range inputs {
		l, err := s.insertLink(ctx, tx, userID, inputs[i], infos[i])
		if err != nil {
			return nil, err
		}
		result = append(result, l)
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Store) BatchUpdate(ctx context.Context, userID int64, ids []int64, groupID *int64, visibility *string) error {
	if len(ids) == 0 {
		return fmt.Errorf("请选择卡片")
	}
	if visibility != nil {
		if err := validateVisibility(*visibility); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		l, err := scanLink(tx.QueryRowContext(ctx, "SELECT "+linkColumns+" FROM links WHERE id=? AND user_id=? AND deleted_at=''", id, userID))
		if err != nil {
			return ErrNotFound
		}
		target := l.GroupID
		if groupID != nil {
			target = *groupID
		}
		g, err := scanGroup(tx.QueryRowContext(ctx, "SELECT "+groupColumns+" FROM groups WHERE id=? AND user_id=? AND deleted_at=''", target, userID))
		if err != nil {
			return fmt.Errorf("目标分组不存在")
		}
		vis := l.Visibility
		if visibility != nil {
			vis = *visibility
		}
		if g.Name == "未分组" && vis == "grouped" {
			return fmt.Errorf("未分组中的卡片不能设为分组可见")
		}
		sortKey := l.SortKey
		if target != l.GroupID {
			var max sql.NullInt64
			_ = tx.QueryRowContext(ctx, "SELECT max(sort_key) FROM links WHERE user_id=? AND group_id=?", userID, target).Scan(&max)
			sortKey = 1024
			if max.Valid {
				sortKey = max.Int64 + 1024
			}
		}
		if _, err = tx.ExecContext(ctx, "UPDATE links SET group_id=?,visibility=?,sort_key=?,updated_at=? WHERE id=?", target, vis, sortKey, Now(), id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) BatchDelete(ctx context.Context, userID int64, ids []int64) error {
	if len(ids) == 0 {
		return fmt.Errorf("请选择卡片")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		result, err := tx.ExecContext(ctx, "UPDATE links SET deleted_at=?,updated_at=? WHERE id=? AND user_id=? AND deleted_at=''", Now(), Now(), id, userID)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		if n != 1 {
			return ErrNotFound
		}
	}
	return tx.Commit()
}
func (s *Store) OrderLinks(ctx context.Context, userID, groupID int64, ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.groupOwned(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if g.SortMode != "manual" {
		return fmt.Errorf("非手动排序下不能拖拽")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	_ = tx.QueryRowContext(ctx, "SELECT count(*) FROM links WHERE user_id=? AND group_id=? AND deleted_at=''", userID, groupID).Scan(&count)
	if count != len(ids) {
		return fmt.Errorf("排序列表不完整")
	}
	seen := map[int64]bool{}
	for i, id := range ids {
		if seen[id] {
			return fmt.Errorf("排序列表包含重复卡片")
		}
		seen[id] = true
		result, err := tx.ExecContext(ctx, "UPDATE links SET sort_key=?,updated_at=? WHERE id=? AND user_id=? AND group_id=? AND deleted_at=''", (i+1)*1024, Now(), id, userID, groupID)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		if n != 1 {
			return ErrNotFound
		}
	}
	return tx.Commit()
}

func (s *Store) sharedLinks(ctx context.Context, memberID, rootGroupID int64) ([]Link, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumnsL+" FROM links l JOIN groups g ON g.id=l.group_id JOIN group_members gm ON gm.group_id=? WHERE gm.user_id=? AND l.deleted_at='' AND g.deleted_at='' AND l.visibility IN('grouped','public') AND (g.id=? OR g.parent_id=?) ORDER BY l.group_id,l.sort_key,l.id", rootGroupID, memberID, rootGroupID, rootGroupID)
	if err != nil {
		return nil, err
	}
	links, err := scanLinks(rows)
	for i := range links {
		links[i].Shared = true
	}
	return links, err
}
func (s *Store) SaveSharedLink(ctx context.Context, userID, linkID, targetGroup int64) (Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumnsL+" FROM links l JOIN groups g ON g.id=l.group_id JOIN group_members gm ON gm.group_id=g.id WHERE l.id=? AND gm.user_id=? AND l.visibility IN('grouped','public') AND l.deleted_at='' AND g.deleted_at=''", linkID, userID)
	if err != nil {
		return Link{}, err
	}
	list, err := scanLinks(rows)
	if err != nil || len(list) == 0 {
		return Link{}, ErrNotFound
	}
	old := list[0]
	input := LinkInput{GroupID: targetGroup, Title: old.Title, URL: old.URL, AltURL: old.AltURL, Remark: old.Remark, Visibility: "private", IconSource: old.IconSource, IconKey: old.IconKey}
	input, info, err := s.prepareLink(ctx, userID, input)
	if err != nil {
		return Link{}, err
	}
	return s.insertLink(ctx, s.db, userID, input, info)
}
func (s *Store) VisitLink(ctx context.Context, userID, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM links l LEFT JOIN groups g ON g.id=l.group_id LEFT JOIN group_members gm ON gm.group_id=g.id AND gm.user_id=? WHERE l.id=? AND l.deleted_at='' AND g.deleted_at='' AND (l.user_id=? OR (gm.user_id=? AND l.visibility IN('grouped','public')))", userID, id, userID, userID).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	_, err = s.db.ExecContext(ctx, "UPDATE links SET click_count=click_count+1,last_opened_at=? WHERE id=?", Now(), id)
	return err
}
func (s *Store) VisitPublicLink(ctx context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	result, err := s.db.ExecContext(ctx, "UPDATE links SET click_count=click_count+1,last_opened_at=? WHERE id=? AND visibility='public' AND deleted_at='' AND user_id IN(SELECT id FROM users WHERE disabled=0)", Now(), id)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) PublicLinks(ctx context.Context) (PublicData, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumnsL+" FROM links l JOIN users u ON u.id=l.user_id JOIN groups g ON g.id=l.group_id WHERE l.visibility='public' AND l.deleted_at='' AND g.deleted_at='' AND u.disabled=0 ORDER BY g.user_id,g.parent_id,g.sort_key,l.sort_key,l.id")
	if err != nil {
		return PublicData{}, err
	}
	links, err := scanLinks(rows)
	if err != nil {
		return PublicData{}, err
	}
	result := PublicData{Groups: []PublicGroup{}}
	positions := map[string]int{}
	for _, l := range links {
		key := fmt.Sprintf("%d/%d", l.UserID, l.GroupID)
		index, ok := positions[key]
		if !ok {
			g, err := scanGroup(s.db.QueryRowContext(ctx, "SELECT "+groupColumns+" FROM groups WHERE id=?", l.GroupID))
			if err != nil {
				return result, err
			}
			owner, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id=?", l.UserID))
			if err != nil {
				return result, err
			}
			g.OwnerName = owner.Name()
			result.Groups = append(result.Groups, PublicGroup{Group: g, Owner: owner, Links: []Link{}})
			index = len(result.Groups) - 1
			positions[key] = index
		}
		result.Groups[index].Links = append(result.Groups[index].Links, l)
	}
	result.Settings, _ = s.siteSettings(ctx)
	admin, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE role='admin' ORDER BY id LIMIT 1"))
	if err == nil {
		result.Preferences = admin.Preferences
	} else {
		result.Preferences = DefaultPreferences()
	}
	return result, nil
}
func (s *Store) Duplicates(ctx context.Context, userID int64, url string, exclude int64) ([]Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	normalized, _, _, _, err := NormalizeURL(url)
	if err != nil {
		return nil, err
	}
	return s.duplicates(ctx, userID, normalized, exclude)
}
func SortedLinks(links []Link, mode string) {
	switch mode {
	case "name":
		sort.SliceStable(links, func(i, j int) bool { return strings.ToLower(links[i].Title) < strings.ToLower(links[j].Title) })
	case "clicks":
		sort.SliceStable(links, func(i, j int) bool { return links[i].ClickCount > links[j].ClickCount })
	case "recent":
		sort.SliceStable(links, func(i, j int) bool { return links[i].CreatedAt > links[j].CreatedAt })
	default:
		sort.SliceStable(links, func(i, j int) bool { return links[i].SortKey < links[j].SortKey })
	}
}
