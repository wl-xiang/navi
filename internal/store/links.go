package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const linkColumns = "id,user_id,group_id,title,url,alt_url,origin,host,domain,remark,visibility,icon_source,icon_key,fetch_state,click_count,last_opened_at,check_state,checked_at,latency_ms,deleted_at,sort_key,created_at,updated_at,fetch_token"
const linkColumnsL = "l.id,l.user_id,l.group_id,l.title,l.url,l.alt_url,l.origin,l.host,l.domain,l.remark,l.visibility,l.icon_source,l.icon_key,l.fetch_state,l.click_count,l.last_opened_at,l.check_state,l.checked_at,l.latency_ms,l.deleted_at,l.sort_key,l.created_at,l.updated_at,l.fetch_token"

// sharedRootExpr 把卡片所属分组映射到顶层分组：共享成员只登记在顶层分组上，
// 子分组的卡片沿用顶层分组的成员可见范围。
const sharedRootExpr = "CASE WHEN g.parent_id != 0 THEN g.parent_id ELSE g.id END"

// executor 统一收口 Exec 与 QueryRow，供事务内外共用。
type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func scanLink(row interface{ Scan(...any) error }) (Link, error) {
	var l Link
	err := row.Scan(&l.ID, &l.UserID, &l.GroupID, &l.Title, &l.URL, &l.AltURL, &l.Origin, &l.Host, &l.Domain, &l.Remark, &l.Visibility, &l.IconSource, &l.IconKey, &l.FetchState, &l.ClickCount, &l.LastOpenedAt, &l.CheckState, &l.CheckedAt, &l.LatencyMs, &l.DeletedAt, &l.SortKey, &l.CreatedAt, &l.UpdatedAt, &l.FetchToken)
	l.Port = effectivePort(l.URL)
	l.IconURL = iconURL(l)
	return l, err
}
func iconURL(l Link) string {
	if l.IconSource == "library" && strings.HasPrefix(l.IconKey, "lib:") {
		return "/api/icons/library/" + strings.TrimPrefix(l.IconKey, "lib:") + ".svg"
	}
	// 只有落库的图标哈希才是 /api/icons/ 下可取回的地址；icon_source=url 在抓取完成前
	// icon_key 存的是原始 URL，不能拼成图标地址，否则前端会加载一张破图。
	if (l.IconSource == "upload" || l.IconSource == "auto" || l.IconSource == "url") && isIconKey(l.IconKey) {
		return "/api/icons/" + l.IconKey
	}
	return ""
}

// isIconKey 判断字符串是否为 icons 表里的 64 位十六进制哈希。
func isIconKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	_, err := hex.DecodeString(key)
	return err == nil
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

// favoriteSet 返回用户收藏的卡片 ID 集合：自己的卡片与成员可见的共享卡片共用同一张收藏表。
func favoriteSet(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, userID int64) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, "SELECT link_id FROM link_favorites WHERE user_id=?", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		result[id] = true
	}
	return result, rows.Err()
}

func applyFavorites(links []Link, favorites map[int64]bool) {
	for i := range links {
		links[i].Favorite = favorites[links[i].ID]
	}
}

func (s *Store) Links(ctx context.Context, userID int64) ([]Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumns+" FROM links WHERE user_id=? AND deleted_at='' ORDER BY group_id,sort_key,id", userID)
	if err != nil {
		return nil, err
	}
	links, err := scanLinks(rows)
	if err != nil {
		return nil, err
	}
	favorites, err := favoriteSet(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	applyFavorites(links, favorites)
	return links, nil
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

// nextSortKey 统一计算分组内下一张卡片的排序键。
func nextSortKey(ctx context.Context, q executor, userID, groupID int64) (int64, error) {
	var max sql.NullInt64
	if err := q.QueryRowContext(ctx, "SELECT max(sort_key) FROM links WHERE user_id=? AND group_id=? AND deleted_at=''", userID, groupID).Scan(&max); err != nil {
		return 0, err
	}
	if max.Valid {
		return max.Int64 + 1024, nil
	}
	return 1024, nil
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

// validateLinkInput 校验并规范化卡片输入，不访问数据库，可被导入流程复用。
func validateLinkInput(input LinkInput) (LinkInput, URLInfo, error) {
	info, err := ParseLinkURLs(input.URL, input.AltURL)
	if err != nil {
		return input, info, err
	}
	if input.Visibility == "" {
		input.Visibility = "private"
	}
	if err = validateVisibility(input.Visibility); err != nil {
		return input, info, err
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
	case "auto":
		// 自动抓取保留已成功抓到的图标哈希；其余残留值一律清空。
		if !isIconKey(input.IconKey) {
			input.IconKey = ""
		}
	case "upload":
		// 上传图标允许先创建卡片后上传，因此空值合法；非空必须是已落库的哈希。
		if input.IconKey != "" && !isIconKey(input.IconKey) {
			return input, info, fmt.Errorf("自定义图标标识无效")
		}
	case "url":
		if input.IconKey == "" {
			return input, info, fmt.Errorf("请填写图标地址")
		}
		if !isIconKey(input.IconKey) {
			normalized, _, _, _, urlErr := NormalizeURL(input.IconKey)
			if urlErr != nil {
				return input, info, fmt.Errorf("图标地址无效：%w", urlErr)
			}
			input.IconKey = normalized
		}
	case "library":
		if !strings.HasPrefix(input.IconKey, "lib:") || len(input.IconKey) <= len("lib:") {
			return input, info, fmt.Errorf("内置图标标识无效")
		}
	case "letter", "title":
		input.IconKey = ""
	default:
		return input, info, fmt.Errorf("图标来源无效")
	}
	return input, info, nil
}

// prepareLink 在统一校验之上再确认目标分组归属与可见范围。
func (s *Store) prepareLink(ctx context.Context, userID int64, input LinkInput) (LinkInput, URLInfo, error) {
	input, info, err := validateLinkInput(input)
	if err != nil {
		return input, info, err
	}
	g, err := s.groupOwned(ctx, input.GroupID, userID)
	if err != nil {
		return input, info, fmt.Errorf("目标分组不存在")
	}
	if g.Name == "未分组" && input.Visibility == "grouped" {
		return input, info, fmt.Errorf("未分组中的卡片不能设为分组可见")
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
func (s *Store) insertLink(ctx context.Context, q executor, userID int64, input LinkInput, info URLInfo) (Link, error) {
	sortKey, err := nextSortKey(ctx, q, userID, input.GroupID)
	if err != nil {
		return Link{}, err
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
	if err != nil {
		return nil, err
	}
	for i := range links {
		var name string
		if err = s.db.QueryRowContext(ctx, "SELECT name FROM groups WHERE id=?", links[i].GroupID).Scan(&name); err != nil {
			return nil, err
		}
		links[i].GroupName = name
	}
	return links, nil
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
	fetchToken := old.FetchToken
	if input.IconSource != "auto" && input.IconSource != "url" {
		// 用户手动指定图标时作废进行中的抓取，避免旧请求覆盖新图标。
		state = "done"
		fetchToken = ""
	} else if input.URL != old.URL || input.IconSource != old.IconSource || input.IconKey != old.IconKey || state == "failed" {
		// 抓取目标发生变化：旧代号作废，下次抓取会写入新代号。
		state = "pending"
		fetchToken = ""
	}
	sortKey := old.SortKey
	if input.GroupID != old.GroupID {
		sortKey, err = nextSortKey(ctx, s.db, userID, input.GroupID)
		if err != nil {
			return Link{}, err
		}
	}
	_, err = s.db.ExecContext(ctx, "UPDATE links SET group_id=?,title=?,url=?,alt_url=?,origin=?,host=?,domain=?,remark=?,visibility=?,icon_source=?,icon_key=?,fetch_state=?,fetch_token=?,sort_key=?,updated_at=? WHERE id=? AND user_id=?", input.GroupID, input.Title, info.URL, info.AltURL, info.Origin, info.Host, info.Domain, input.Remark, input.Visibility, input.IconSource, input.IconKey, state, fetchToken, sortKey, Now(), id, userID)
	if err != nil {
		return Link{}, err
	}
	updated, err := s.ownedLink(ctx, userID, id)
	if err != nil {
		return Link{}, err
	}
	var favorite int
	if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM link_favorites WHERE user_id=? AND link_id=?", userID, id).Scan(&favorite); err != nil {
		return Link{}, err
	}
	updated.Favorite = favorite > 0
	return updated, nil
}

// SetFavorite 收藏或取消收藏卡片：自己的卡片与成员可见的共享卡片都可以收藏，收藏只对当前用户生效。
func (s *Store) SetFavorite(ctx context.Context, userID, linkID int64, favorite bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM links l LEFT JOIN groups g ON g.id=l.group_id LEFT JOIN group_members gm ON gm.group_id=("+sharedRootExpr+") AND gm.user_id=? WHERE l.id=? AND l.deleted_at='' AND g.deleted_at='' AND (l.user_id=? OR (gm.user_id=? AND l.visibility IN('grouped','public')))", userID, linkID, userID, userID).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	if favorite {
		_, err = s.db.ExecContext(ctx, "INSERT OR IGNORE INTO link_favorites(user_id,link_id,created_at) VALUES(?,?,?)", userID, linkID, Now())
		return err
	}
	_, err = s.db.ExecContext(ctx, "DELETE FROM link_favorites WHERE user_id=? AND link_id=?", userID, linkID)
	return err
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
	result := []Link{}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		for i := range inputs {
			l, err := s.insertLink(ctx, tx, userID, inputs[i], infos[i])
			if err != nil {
				return err
			}
			result = append(result, l)
		}
		return nil
	})
	if err != nil {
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
	return s.withTx(ctx, func(tx *sql.Tx) error {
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
				sortKey, err = nextSortKey(ctx, tx, userID, target)
				if err != nil {
					return err
				}
			}
			if _, err = tx.ExecContext(ctx, "UPDATE links SET group_id=?,visibility=?,sort_key=?,updated_at=? WHERE id=?", target, vis, sortKey, Now(), id); err != nil {
				return err
			}
		}
		return nil
	})
}
func (s *Store) BatchDelete(ctx context.Context, userID int64, ids []int64) error {
	if len(ids) == 0 {
		return fmt.Errorf("请选择卡片")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withTx(ctx, func(tx *sql.Tx) error {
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
		return nil
	})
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
	return s.withTx(ctx, func(tx *sql.Tx) error {
		_, current, err := linkOrderInGroup(ctx, tx, userID, groupID)
		if err != nil {
			return err
		}
		if len(current) != len(ids) {
			return fmt.Errorf("排序列表不完整")
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if seen[id] {
				return fmt.Errorf("排序列表包含重复卡片")
			}
			if _, ok := current[id]; !ok {
				return ErrNotFound
			}
			seen[id] = true
		}
		return applyLinkOrder(ctx, tx, userID, groupID, ids, current)
	})
}

// MoveLink 在单个事务中完成“移动卡片 + 重排源分组与目标分组”，避免多请求部分失败导致界面与服务端不一致。
func (s *Store) MoveLink(ctx context.Context, userID, linkID, targetGroupID int64, targetIndex int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	link, err := s.ownedLink(ctx, userID, linkID)
	if err != nil {
		return err
	}
	target, err := s.groupOwned(ctx, targetGroupID, userID)
	if err != nil {
		return fmt.Errorf("目标分组不存在")
	}
	if target.SortMode != "manual" {
		return fmt.Errorf("非手动排序下不能拖拽")
	}
	source, err := s.groupOwned(ctx, link.GroupID, userID)
	if err != nil {
		return err
	}
	if source.ID != target.ID && source.SortMode != "manual" {
		return fmt.Errorf("非手动排序下不能拖拽")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if source.ID != target.ID {
			if _, err := tx.ExecContext(ctx, "UPDATE links SET group_id=?,updated_at=? WHERE id=? AND user_id=?", target.ID, Now(), linkID, userID); err != nil {
				return err
			}
			// 源分组只是少了一张卡片，剩余卡片相对顺序不变，稀疏键无需重写。
			sourceIDs, sourceKeys, err := linkOrderInGroup(ctx, tx, userID, source.ID)
			if err != nil {
				return err
			}
			if err = applyLinkOrder(ctx, tx, userID, source.ID, sourceIDs, sourceKeys); err != nil {
				return err
			}
		}
		targetIDs, targetKeys, err := linkOrderInGroup(ctx, tx, userID, target.ID)
		if err != nil {
			return err
		}
		targetIDs = removeID(targetIDs, linkID)
		if targetIndex < 0 {
			targetIndex = 0
		}
		if targetIndex > len(targetIDs) {
			targetIndex = len(targetIDs)
		}
		ordered := make([]int64, 0, len(targetIDs)+1)
		ordered = append(ordered, targetIDs[:targetIndex]...)
		ordered = append(ordered, linkID)
		ordered = append(ordered, targetIDs[targetIndex:]...)
		return applyLinkOrder(ctx, tx, userID, target.ID, ordered, targetKeys)
	})
}

// linkOrderInGroup 返回分组内按当前顺序排列的卡片 ID 及其排序键。
func linkOrderInGroup(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, userID, groupID int64) ([]int64, map[int64]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT id,sort_key FROM links WHERE user_id=? AND group_id=? AND deleted_at='' ORDER BY sort_key,id", userID, groupID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ids := []int64{}
	keys := map[int64]int64{}
	for rows.Next() {
		var id, key int64
		if err = rows.Scan(&id, &key); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
		keys[id] = key
	}
	return ids, keys, rows.Err()
}

// sparseSortKeys 只为相对顺序被破坏的项重新分配排序键：顺序不变的项保持原键，
// 拖拽一项时只写回真正变化的行，而不是整组重排。
func sparseSortKeys(current map[int64]int64, ids []int64) map[int64]int64 {
	next := make(map[int64]int64, len(ids))
	var prev int64
	for _, id := range ids {
		key := current[id]
		if key <= prev {
			key = prev + 1024
		}
		next[id] = key
		prev = key
	}
	return next
}

// applyLinkOrder 按稀疏排序键写回顺序发生变化的卡片。
func applyLinkOrder(ctx context.Context, tx *sql.Tx, userID, groupID int64, ordered []int64, current map[int64]int64) error {
	now := Now()
	next := sparseSortKeys(current, ordered)
	for _, id := range ordered {
		if existing, ok := current[id]; ok && existing == next[id] {
			continue
		}
		if _, err := tx.ExecContext(ctx, "UPDATE links SET sort_key=?,updated_at=? WHERE id=? AND user_id=? AND group_id=? AND deleted_at=''", next[id], now, id, userID, groupID); err != nil {
			return err
		}
	}
	return nil
}

func removeID(ids []int64, id int64) []int64 {
	result := make([]int64, 0, len(ids))
	for _, item := range ids {
		if item != id {
			result = append(result, item)
		}
	}
	return result
}

func (s *Store) sharedLinks(ctx context.Context, memberID, rootGroupID int64) ([]Link, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumnsL+" FROM links l JOIN groups g ON g.id=l.group_id JOIN group_members gm ON gm.group_id=? WHERE gm.user_id=? AND l.deleted_at='' AND g.deleted_at='' AND l.visibility IN('grouped','public') AND (g.id=? OR g.parent_id=?) ORDER BY l.group_id,l.sort_key,l.id", rootGroupID, memberID, rootGroupID, rootGroupID)
	if err != nil {
		return nil, err
	}
	links, err := scanLinks(rows)
	if err != nil {
		return nil, err
	}
	favorites, err := favoriteSet(ctx, s.db, memberID)
	if err != nil {
		return nil, err
	}
	applyFavorites(links, favorites)
	for i := range links {
		links[i].Shared = true
	}
	return links, nil
}

// SaveSharedLinks 把多张共享卡片批量添加到自己的分组（未分组同样可以），复制出的卡片归自己所有且为私有。
func (s *Store) SaveSharedLinks(ctx context.Context, userID int64, linkIDs []int64, targetGroup int64) ([]Link, error) {
	if len(linkIDs) == 0 {
		return nil, fmt.Errorf("请选择卡片")
	}
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(linkIDs))
	for _, id := range linkIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) > 200 {
		return nil, fmt.Errorf("一次最多添加 200 张卡片")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	inputs := make([]LinkInput, 0, len(ids))
	infos := make([]URLInfo, 0, len(ids))
	for _, linkID := range ids {
		rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumnsL+" FROM links l JOIN groups g ON g.id=l.group_id JOIN group_members gm ON gm.group_id=("+sharedRootExpr+") WHERE l.id=? AND gm.user_id=? AND l.visibility IN('grouped','public') AND l.deleted_at='' AND g.deleted_at=''", linkID, userID)
		if err != nil {
			return nil, err
		}
		list, err := scanLinks(rows)
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, ErrNotFound
		}
		old := list[0]
		input, info, err := s.prepareLink(ctx, userID, LinkInput{GroupID: targetGroup, Title: old.Title, URL: old.URL, AltURL: old.AltURL, Remark: old.Remark, Visibility: "private", IconSource: old.IconSource, IconKey: old.IconKey})
		if err != nil {
			return nil, err
		}
		inputs = append(inputs, input)
		infos = append(infos, info)
	}
	created := make([]Link, 0, len(inputs))
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		for i := range inputs {
			link, err := s.insertLink(ctx, tx, userID, inputs[i], infos[i])
			if err != nil {
				return err
			}
			created = append(created, link)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// SaveSharedLink 收藏共享卡片：可见范围与列表、访问统计保持一致，子分组卡片同样允许收藏。
func (s *Store) SaveSharedLink(ctx context.Context, userID, linkID, targetGroup int64) (Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumnsL+" FROM links l JOIN groups g ON g.id=l.group_id JOIN group_members gm ON gm.group_id=("+sharedRootExpr+") WHERE l.id=? AND gm.user_id=? AND l.visibility IN('grouped','public') AND l.deleted_at='' AND g.deleted_at=''", linkID, userID)
	if err != nil {
		return Link{}, err
	}
	list, err := scanLinks(rows)
	if err != nil {
		return Link{}, err
	}
	if len(list) == 0 {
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

// VisitLink 记录访问次数，可见范围与共享列表一致（子分组沿用顶层分组成员）。
func (s *Store) VisitLink(ctx context.Context, userID, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM links l LEFT JOIN groups g ON g.id=l.group_id LEFT JOIN group_members gm ON gm.group_id=("+sharedRootExpr+") AND gm.user_id=? WHERE l.id=? AND l.deleted_at='' AND g.deleted_at='' AND (l.user_id=? OR (gm.user_id=? AND l.visibility IN('grouped','public')))", userID, id, userID, userID).Scan(&count)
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
	// 分组与归属用户各查一次建映射，避免按卡片逐条查询造成 N+1。
	groupRows, err := s.db.QueryContext(ctx, "SELECT "+groupColumns+" FROM groups WHERE deleted_at='' AND id IN (SELECT l.group_id FROM links l JOIN users u ON u.id=l.user_id WHERE l.visibility='public' AND l.deleted_at='' AND u.disabled=0)")
	if err != nil {
		return PublicData{}, err
	}
	groups, err := scanGroups(groupRows)
	if err != nil {
		return PublicData{}, err
	}
	groupByID := make(map[int64]Group, len(groups))
	for _, g := range groups {
		groupByID[g.ID] = g
	}
	userRows, err := s.db.QueryContext(ctx, "SELECT "+userColumns+" FROM users WHERE id IN (SELECT l.user_id FROM links l JOIN groups g ON g.id=l.group_id WHERE l.visibility='public' AND l.deleted_at='' AND g.deleted_at='')")
	if err != nil {
		return PublicData{}, err
	}
	defer userRows.Close()
	userByID := map[int64]User{}
	for userRows.Next() {
		u, scanErr := scanUser(userRows)
		if scanErr != nil {
			return PublicData{}, scanErr
		}
		userByID[u.ID] = u
	}
	if err = userRows.Err(); err != nil {
		return PublicData{}, err
	}
	result := PublicData{Groups: []PublicGroup{}}
	positions := map[int64]int{}
	for _, l := range links {
		g, hasGroup := groupByID[l.GroupID]
		owner, hasOwner := userByID[l.UserID]
		if !hasGroup || !hasOwner || owner.Disabled {
			continue
		}
		index, ok := positions[l.GroupID]
		if !ok {
			result.Groups = append(result.Groups, PublicGroup{
				Group: PublicGroupInfo{ID: g.ID, Name: g.Name, ParentID: g.ParentID},
				Owner: PublicOwner{ID: owner.ID, DisplayName: owner.Name()},
				Links: []PublicLink{},
			})
			index = len(result.Groups) - 1
			positions[l.GroupID] = index
		}
		result.Groups[index].Links = append(result.Groups[index].Links, l.Public())
	}
	result.Settings, _ = s.siteSettings(ctx)
	admin, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE role='admin' ORDER BY id LIMIT 1"))
	if err == nil {
		result.Preferences = PublicPreferences{Accent: preferenceString(admin.Preferences, "accent", "blue"), Radius: preferenceInt(admin.Preferences, "radius", 20), Background: preferenceString(admin.Preferences, "background", "")}
	} else {
		result.Preferences = PublicPreferences{Accent: "blue", Radius: 20}
	}
	return result, nil
}
