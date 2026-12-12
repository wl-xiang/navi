package store

import (
	"context"
)

func (s *Store) siteSettings(ctx context.Context) (SiteSettings, error) {
	settings := SiteSettings{SiteTitle: "Navi", SiteDescription: "离线优先的团队导航", WelcomeText: "把常用的网站，放在一个地方。"}
	rows, err := s.db.QueryContext(ctx, "SELECT key,value FROM settings")
	if err != nil {
		return settings, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err = rows.Scan(&key, &value); err != nil {
			return settings, err
		}
		switch key {
		case "site_title":
			settings.SiteTitle = value
		case "site_logo":
			settings.SiteLogo = value
		case "site_favicon":
			settings.SiteFavicon = value
		case "site_description":
			settings.SiteDescription = value
		case "welcome_text":
			settings.WelcomeText = value
		}
	}
	return settings, rows.Err()
}
func (s *Store) Settings(ctx context.Context) (SiteSettings, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.siteSettings(ctx)
}
func (s *Store) UpdateSettings(ctx context.Context, value SiteSettings) error {
	if value.SiteTitle == "" || len([]rune(value.SiteTitle)) > 100 {
		return ErrConflict
	}
	if len([]rune(value.WelcomeText)) > 500 || len([]rune(value.SiteDescription)) > 200 {
		return ErrConflict
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for key, item := range map[string]string{"site_title": value.SiteTitle, "site_logo": value.SiteLogo, "site_favicon": value.SiteFavicon, "site_description": value.SiteDescription, "welcome_text": value.WelcomeText} {
		if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, item); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) LinksToCheck(ctx context.Context, userID int64) ([]Link, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT "+linkColumns+" FROM links WHERE user_id=? AND deleted_at='' ORDER BY id", userID)
	if err != nil {
		return nil, err
	}
	return scanLinks(rows)
}
func (s *Store) UpdateCheckState(ctx context.Context, linkID int64, state string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, "UPDATE links SET check_state=?,checked_at=? WHERE id=?", state, Now(), linkID)
	return err
}
