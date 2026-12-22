package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const groupColumns = "id,user_id,name,sort_key,columns,parent_id,sort_mode,deleted_at,created_at,updated_at"
const groupColumnsG = "g.id,g.user_id,g.name,g.sort_key,g.columns,g.parent_id,g.sort_mode,g.deleted_at,g.created_at,g.updated_at"

func scanGroup(row interface{ Scan(...any) error }) (Group, error) {
	var g Group
	err := row.Scan(&g.ID, &g.UserID, &g.Name, &g.SortKey, &g.Columns, &g.ParentID, &g.SortMode, &g.DeletedAt, &g.CreatedAt, &g.UpdatedAt)
	return g, err
}
func scanGroups(rows *sql.Rows) ([]Group, error) {
	defer rows.Close()
	result := []Group{}
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, g)
	}
	return result, rows.Err()
}

// nextGroupSortKey 统一计算分组在同级中的下一个排序键。
func nextGroupSortKey(ctx context.Context, q executor, userID, parentID int64) (int64, error) {
	var max sql.NullInt64
	if err := q.QueryRowContext(ctx, "SELECT max(sort_key) FROM groups WHERE user_id=? AND parent_id=? AND deleted_at='' AND name!='未分组'", userID, parentID).Scan(&max); err != nil {
		return 0, err
	}
	if max.Valid {
		return max.Int64 + 1024, nil
	}
	return 1024, nil
}

func (s *Store) ownedGroups(ctx context.Context, userID int64) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+groupColumns+" FROM groups WHERE user_id=? AND deleted_at='' ORDER BY sort_key,id", userID)
	if err != nil {
		return nil, err
	}
	groups, err := scanGroups(rows)
	if err != nil {
		return nil, err
	}
	rows, err = s.db.QueryContext(ctx, "SELECT group_id,count(*) FROM links WHERE user_id=? AND deleted_at='' GROUP BY group_id", userID)
	if err != nil {
		return nil, err
	}
	counts := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err = rows.Scan(&id, &n); err != nil {
			rows.Close()
			return nil, err
		}
		counts[id] = n
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	roots := []Group{}
	for i := range groups {
		g := groups[i]
		g.LinkCount = counts[g.ID]
		if g.ParentID == 0 {
			roots = append(roots, g)
		}
	}
	for i := range roots {
		for _, g := range groups {
			if g.ParentID == roots[i].ID {
				roots[i].Children = append(roots[i].Children, g)
				roots[i].LinkCount += g.LinkCount
			}
		}
	}
	return roots, nil
}

func (s *Store) Groups(ctx context.Context, userID int64) ([]Group, []SharedGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	owned, err := s.ownedGroups(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+groupColumnsG+" FROM groups g JOIN group_members gm ON gm.group_id=g.id JOIN users u ON u.id=g.user_id WHERE gm.user_id=? AND g.parent_id=0 AND g.deleted_at='' AND u.disabled=0 ORDER BY g.sort_key,g.id", userID)
	if err != nil {
		return nil, nil, err
	}
	parents, err := scanGroups(rows)
	if err != nil {
		return nil, nil, err
	}
	shared := []SharedGroup{}
	for _, parent := range parents {
		owner, err := scanUser(s.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id=?", parent.UserID))
		if err != nil {
			return nil, nil, err
		}
		allRows, err := s.db.QueryContext(ctx, "SELECT "+groupColumns+" FROM groups WHERE user_id=? AND deleted_at='' AND (id=? OR parent_id=?) ORDER BY sort_key,id", parent.UserID, parent.ID, parent.ID)
		if err != nil {
			return nil, nil, err
		}
		all, err := scanGroups(allRows)
		if err != nil {
			return nil, nil, err
		}
		links, err := s.sharedLinks(ctx, userID, parent.ID)
		if err != nil {
			return nil, nil, err
		}
		counts := map[int64]int{}
		for _, l := range links {
			counts[l.GroupID]++
		}
		for i := range all {
			all[i].Shared = true
			all[i].OwnerName = owner.Name()
			all[i].LinkCount = counts[all[i].ID]
			if all[i].ID == parent.ID {
				parent = all[i]
			}
		}
		for _, g := range all {
			if g.ParentID == parent.ID {
				parent.Children = append(parent.Children, g)
				parent.LinkCount += g.LinkCount
			}
		}
		shared = append(shared, SharedGroup{Group: parent, Owner: owner.Summary(), Links: links})
	}
	return owned, shared, nil
}

func (s *Store) groupOwned(ctx context.Context, id, userID int64) (Group, error) {
	g, err := scanGroup(s.db.QueryRowContext(ctx, "SELECT "+groupColumns+" FROM groups WHERE id=? AND user_id=? AND deleted_at=''", id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrNotFound
	}
	return g, err
}
func (s *Store) DefaultGroup(ctx context.Context, userID int64) (Group, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, err := scanGroup(s.db.QueryRowContext(ctx, "SELECT "+groupColumns+" FROM groups WHERE user_id=? AND name='未分组' AND parent_id=0 AND deleted_at=''", userID))
	return g, err
}

func (s *Store) CreateGroup(ctx context.Context, userID int64, name string, parentID int64) (Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 50 {
		return Group{}, fmt.Errorf("分组名称长度为 1 到 50 个字符")
	}
	if name == "未分组" {
		return Group{}, ErrConflict
	}
	if parentID != 0 {
		parent, err := s.groupOwned(ctx, parentID, userID)
		if err != nil {
			return Group{}, err
		}
		if parent.ParentID != 0 || parent.Name == "未分组" {
			return Group{}, fmt.Errorf("子分组只能建在普通顶层分组下")
		}
	}
	sortKey, err := nextGroupSortKey(ctx, s.db, userID, parentID)
	if err != nil {
		return Group{}, err
	}
	now := Now()
	result, err := s.db.ExecContext(ctx, "INSERT INTO groups(user_id,name,sort_key,parent_id,created_at,updated_at) VALUES(?,?,?,?,?,?)", userID, name, sortKey, parentID, now, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return Group{}, ErrConflict
		}
		return Group{}, err
	}
	id, _ := result.LastInsertId()
	return scanGroup(s.db.QueryRowContext(ctx, "SELECT "+groupColumns+" FROM groups WHERE id=?", id))
}

type GroupPatch struct {
	Name     *string `json:"name"`
	Columns  *int    `json:"columns"`
	SortMode *string `json:"sort_mode"`
	ParentID *int64  `json:"parent_id"`
}

func (s *Store) UpdateGroup(ctx context.Context, userID, id int64, patch GroupPatch) (Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.groupOwned(ctx, id, userID)
	if err != nil {
		return Group{}, err
	}
	if g.Name == "未分组" && (patch.Name != nil || patch.ParentID != nil || patch.SortMode != nil) {
		return Group{}, fmt.Errorf("未分组不能修改")
	}
	name := g.Name
	if patch.Name != nil {
		name = strings.TrimSpace(*patch.Name)
		if name == "" || len([]rune(name)) > 50 || name == "未分组" {
			return Group{}, fmt.Errorf("分组名称无效")
		}
	}
	columns := g.Columns
	if patch.Columns != nil {
		columns = *patch.Columns
		if columns != 0 && (columns < 2 || columns > 8) {
			return Group{}, fmt.Errorf("列数只能为自动或 2 到 8")
		}
		if g.ParentID != 0 && columns != 0 {
			return Group{}, fmt.Errorf("子分组沿用父分组列数")
		}
	}
	mode := g.SortMode
	if patch.SortMode != nil {
		mode = *patch.SortMode
		if mode != "manual" && mode != "name" && mode != "clicks" && mode != "recent" {
			return Group{}, fmt.Errorf("排序方式无效")
		}
	}
	parentID := g.ParentID
	sortKey := g.SortKey
	if patch.ParentID != nil {
		parentID = *patch.ParentID
		if parentID == id {
			return Group{}, fmt.Errorf("不能把分组移动到自己下面")
		}
		var childCount int
		if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM groups WHERE parent_id=? AND deleted_at=''", id).Scan(&childCount); err != nil {
			return Group{}, err
		}
		if parentID != 0 {
			if childCount > 0 {
				return Group{}, fmt.Errorf("包含子分组的分组不能再移动到其他分组下")
			}
			parent, err := s.groupOwned(ctx, parentID, userID)
			if err != nil || parent.ParentID != 0 || parent.Name == "未分组" {
				return Group{}, fmt.Errorf("目标上级分组无效")
			}
			columns = 0
		}
		// 只有上级分组真的变化时才重算排序键，重命名不会改变分组顺序。
		if parentID != g.ParentID {
			sortKey, err = nextGroupSortKey(ctx, s.db, userID, parentID)
			if err != nil {
				return Group{}, err
			}
		}
	}
	_, err = s.db.ExecContext(ctx, "UPDATE groups SET name=?,columns=?,sort_mode=?,parent_id=?,sort_key=?,updated_at=? WHERE id=?", name, columns, mode, parentID, sortKey, Now(), id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return Group{}, ErrConflict
		}
		return Group{}, err
	}
	return s.groupOwned(ctx, id, userID)
}

func (s *Store) DeleteGroup(ctx context.Context, userID, id int64, moveLinks bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.groupOwned(ctx, id, userID)
	if err != nil {
		return err
	}
	if g.Name == "未分组" {
		return fmt.Errorf("未分组不能删除")
	}
	now := Now()
	return s.withTx(ctx, func(tx *sql.Tx) error {
		ids := []int64{id}
		rows, err := tx.QueryContext(ctx, "SELECT id FROM groups WHERE user_id=? AND parent_id=?", userID, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var child int64
			if err = rows.Scan(&child); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, child)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		args := []any{userID}
		for _, groupID := range ids {
			args = append(args, groupID)
		}
		if _, err = tx.ExecContext(ctx, "UPDATE groups SET deleted_at=?,updated_at=? WHERE user_id=? AND id IN("+marks+")", append([]any{now, now, userID}, args[1:]...)...); err != nil {
			return err
		}
		if moveLinks {
			var ungrouped int64
			if err = tx.QueryRowContext(ctx, "SELECT id FROM groups WHERE user_id=? AND name='未分组'", userID).Scan(&ungrouped); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE links SET group_id=?,visibility=CASE WHEN visibility='grouped' THEN 'private' ELSE visibility END,updated_at=? WHERE user_id=? AND group_id IN("+marks+")", append([]any{ungrouped, Now(), userID}, args[1:]...)...); err != nil {
				return err
			}
			return nil
		}
		_, err = tx.ExecContext(ctx, "UPDATE links SET deleted_at=?,updated_at=? WHERE user_id=? AND group_id IN("+marks+")", append([]any{now, now, userID}, args[1:]...)...)
		return err
	})
}

func (s *Store) OrderGroups(ctx context.Context, userID, parentID int64, ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT id,sort_key FROM groups WHERE user_id=? AND parent_id=? AND deleted_at='' AND name!='未分组'", userID, parentID)
		if err != nil {
			return err
		}
		current := map[int64]int64{}
		for rows.Next() {
			var id, key int64
			if err = rows.Scan(&id, &key); err != nil {
				rows.Close()
				return err
			}
			current[id] = key
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if len(current) != len(ids) {
			return fmt.Errorf("排序列表不完整")
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if seen[id] {
				return fmt.Errorf("排序列表包含重复分组")
			}
			if _, ok := current[id]; !ok {
				return ErrNotFound
			}
			seen[id] = true
		}
		// 稀疏排序键：只更新相对顺序发生变化的行。
		next := sparseSortKeys(current, ids)
		now := Now()
		for _, id := range ids {
			if current[id] == next[id] {
				continue
			}
			if _, err = tx.ExecContext(ctx, "UPDATE groups SET sort_key=?,updated_at=? WHERE id=? AND user_id=? AND parent_id=? AND deleted_at='' AND name!='未分组'", next[id], now, id, userID, parentID); err != nil {
				return err
			}
		}
		return nil
	})
}

// Members 返回分组成员的公开信息，不包含偏好、角色等内部字段。
func (s *Store) Members(ctx context.Context, userID, groupID int64) ([]UserSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, err := s.groupOwned(ctx, groupID, userID)
	if err != nil {
		return nil, err
	}
	if g.ParentID != 0 || g.Name == "未分组" {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+userColumnsU+" FROM users u JOIN group_members gm ON gm.user_id=u.id WHERE gm.group_id=? ORDER BY u.username", groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []UserSummary{}
	for rows.Next() {
		u, e := scanUser(rows)
		if e != nil {
			return nil, e
		}
		result = append(result, u.Summary())
	}
	return result, rows.Err()
}
func (s *Store) ReplaceMembers(ctx context.Context, userID, groupID int64, ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.groupOwned(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if g.ParentID != 0 || g.Name == "未分组" {
		return ErrForbidden
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err = tx.ExecContext(ctx, "DELETE FROM group_members WHERE group_id=?", groupID); err != nil {
			return err
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if id == userID || seen[id] {
				continue
			}
			seen[id] = true
			var exists int
			if err = tx.QueryRowContext(ctx, "SELECT 1 FROM users WHERE id=? AND disabled=0", id).Scan(&exists); err != nil {
				return fmt.Errorf("用户 %d 不存在或已禁用", id)
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO group_members(group_id,user_id) VALUES(?,?)", groupID, id); err != nil {
				return err
			}
		}
		return nil
	})
}
