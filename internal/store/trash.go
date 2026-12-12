package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

func (s *Store) Trash(ctx context.Context, userID int64) ([]TrashItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := []TrashItem{}
	type deletedLink struct {
		id, groupID   int64
		name, deleted string
	}
	deletedLinks := []deletedLink{}
	rows, err := s.db.QueryContext(ctx, "SELECT id,title,deleted_at,group_id FROM links WHERE user_id=? AND deleted_at!=''", userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, groupID int64
		var name, deleted string
		_ = rows.Scan(&id, &name, &deleted, &groupID)
		deletedLinks = append(deletedLinks, deletedLink{id: id, groupID: groupID, name: name, deleted: deleted})
	}
	rows.Close()
	for _, link := range deletedLinks {
		var groupName string
		_ = s.db.QueryRowContext(ctx, "SELECT name FROM groups WHERE id=?", link.groupID).Scan(&groupName)
		result = append(result, TrashItem{ID: link.id, Kind: "link", Name: link.name, GroupName: groupName, DeletedAt: link.deleted, DaysLeft: daysLeft(link.deleted)})
	}
	rows, err = s.db.QueryContext(ctx, "SELECT id,name,deleted_at FROM groups WHERE user_id=? AND deleted_at!='' AND name!='未分组'", userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var name, deleted string
		_ = rows.Scan(&id, &name, &deleted)
		result = append(result, TrashItem{ID: id, Kind: "group", Name: name, DeletedAt: deleted, DaysLeft: daysLeft(deleted)})
	}
	rows.Close()
	sort.SliceStable(result, func(i, j int) bool { return result[i].DeletedAt > result[j].DeletedAt })
	return result, nil
}
func daysLeft(deleted string) int {
	t, err := time.Parse("2006-01-02T15:04:05.000Z", deleted)
	if err != nil {
		return 0
	}
	days := 30 - int(time.Since(t).Hours()/24)
	if days < 0 {
		return 0
	}
	return days
}
func (s *Store) RestoreTrash(ctx context.Context, userID, id int64, kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if kind == "link" {
		var groupID int64
		var deleted string
		if err = tx.QueryRowContext(ctx, "SELECT group_id,deleted_at FROM links WHERE id=? AND user_id=? AND deleted_at!=''", id, userID).Scan(&groupID, &deleted); err != nil {
			return ErrNotFound
		}
		var active int
		err = tx.QueryRowContext(ctx, "SELECT 1 FROM groups WHERE id=? AND user_id=? AND deleted_at=''", groupID, userID).Scan(&active)
		if err != nil {
			if err = tx.QueryRowContext(ctx, "SELECT id FROM groups WHERE user_id=? AND name='未分组'", userID).Scan(&groupID); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE links SET group_id=?,visibility=CASE WHEN visibility='grouped' THEN 'private' ELSE visibility END WHERE id=?", groupID, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE links SET deleted_at='',updated_at=? WHERE id=? AND user_id=?", Now(), id, userID)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if kind != "group" {
		return fmt.Errorf("回收站类型无效")
	}
	var deleted string
	var parentID int64
	if err = tx.QueryRowContext(ctx, "SELECT deleted_at,parent_id FROM groups WHERE id=? AND user_id=? AND deleted_at!=''", id, userID).Scan(&deleted, &parentID); err != nil {
		return ErrNotFound
	}
	if parentID != 0 {
		var active int
		if err = tx.QueryRowContext(ctx, "SELECT 1 FROM groups WHERE id=? AND user_id=? AND deleted_at=''", parentID, userID).Scan(&active); err != nil {
			parentID = 0
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE groups SET deleted_at='',parent_id=?,updated_at=? WHERE id=? AND user_id=?", parentID, Now(), id, userID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE groups SET deleted_at='',updated_at=? WHERE parent_id=? AND user_id=? AND deleted_at=?", Now(), id, userID, deleted); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE links SET deleted_at='',updated_at=? WHERE user_id=? AND deleted_at=? AND group_id IN(SELECT id FROM groups WHERE user_id=? AND (id=? OR parent_id=?))", Now(), userID, deleted, userID, id, id); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) PurgeTrash(ctx context.Context, userID, id int64, kind string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == "group" {
		rows, err := s.db.QueryContext(ctx, "SELECT id FROM groups WHERE user_id=? AND deleted_at!='' AND (id=? OR parent_id=?)", userID, id, id)
		if err != nil {
			return err
		}
		ids := []int64{id}
		for rows.Next() {
			var value int64
			_ = rows.Scan(&value)
			ids = append(ids, value)
		}
		rows.Close()
		marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		args := []any{userID}
		for _, value := range ids {
			args = append(args, value)
		}
		if _, err = s.db.ExecContext(ctx, "DELETE FROM links WHERE user_id=? AND group_id IN("+marks+")", args...); err != nil {
			return err
		}
		_, err = s.db.ExecContext(ctx, "DELETE FROM groups WHERE user_id=? AND id IN("+marks+")", args...)
		return err
	}
	result, err := s.db.ExecContext(ctx, "DELETE FROM links WHERE id=? AND user_id=? AND deleted_at!=''", id, userID)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
func (s *Store) CleanupTrash(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := time.Now().Add(-30 * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")
	if _, err := s.db.ExecContext(ctx, "DELETE FROM links WHERE deleted_at!='' AND deleted_at<?", cutoff); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM groups WHERE deleted_at!='' AND deleted_at<?", cutoff); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM icons WHERE hash NOT IN(SELECT icon_key FROM links WHERE icon_key!='')")
	return err
}
