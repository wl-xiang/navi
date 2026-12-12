package store

import (
	"context"
	"strings"
	"testing"
)

func TestSiteSettingsAndRadiusPreference(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.EnsureDefaultAdmin(ctx, "admin1234"); err != nil {
		t.Fatal(err)
	}

	settings, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if settings.SiteTitle != "Navi" || settings.SiteDescription != "离线优先的团队导航" {
		t.Fatalf("默认站点元数据错误：%+v", settings)
	}
	settings.SiteTitle = "Team Navi"
	settings.SiteDescription = "团队内部常用网站入口"
	settings.SiteFavicon = "custom.svg"
	if err = s.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	saved, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if saved != settings {
		t.Fatalf("站点设置未持久化：got %+v want %+v", saved, settings)
	}
	if err = s.UpdateSettings(ctx, SiteSettings{SiteTitle: "Navi", SiteDescription: strings.Repeat("字", 201)}); err != ErrConflict {
		t.Fatalf("过长网站说明错误=%v", err)
	}

	admin, err := s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if admin.Preferences["radius"] != float64(16) {
		t.Fatalf("默认圆角=%v", admin.Preferences["radius"])
	}
	admin.Preferences["radius"] = 22
	if err = s.UpdatePreferences(ctx, admin.ID, admin.Preferences); err != nil {
		t.Fatal(err)
	}
	admin, err = s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if admin.Preferences["radius"] != float64(22) {
		t.Fatalf("保存圆角=%v", admin.Preferences["radius"])
	}
}
