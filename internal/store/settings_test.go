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
	if admin.Preferences["radius"] != 16 {
		t.Fatalf("默认圆角=%v", admin.Preferences["radius"])
	}
	admin.Preferences["radius"] = 22
	if _, err = s.UpdatePreferences(ctx, admin.ID, admin.Preferences); err != nil {
		t.Fatal(err)
	}
	admin, err = s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if admin.Preferences["radius"] != 22 {
		t.Fatalf("保存圆角=%v", admin.Preferences["radius"])
	}
}

// TestUpdatePreferencesRejectsInvalidValues 非法偏好不应该落库。
func TestUpdatePreferencesRejectsInvalidValues(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.EnsureDefaultAdmin(ctx, "admin1234"); err != nil {
		t.Fatal(err)
	}
	admin, err := s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	cases := []map[string]any{
		{"hidden_shared_groups": "x"},
		{"collapsed_groups": nil},
		{"show_frequent": "yes"},
		{"card_view": "grid"},
		{"accent": "black"},
		{"radius": 999},
		{"unknown_option": true},
	}
	for _, payload := range cases {
		if _, err = s.UpdatePreferences(ctx, admin.ID, payload); err == nil {
			t.Fatalf("非法偏好未被拒绝：%v", payload)
		}
	}
	// 部分提交时服务端会补齐默认值，避免前端拿到缺少键的偏好。
	normalized, err := s.UpdatePreferences(ctx, admin.ID, map[string]any{"radius": 20})
	if err != nil {
		t.Fatal(err)
	}
	if normalized["radius"] != 20 || normalized["card_view"] != "detail" {
		t.Fatalf("部分提交未合并默认值：%v", normalized)
	}
	// 四种呈现方式（含新增的列表）都必须被接受。
	for _, view := range []string{"detail", "compact", "icon", "list"} {
		updated, updateErr := s.UpdatePreferences(ctx, admin.ID, map[string]any{"card_view": view})
		if updateErr != nil || updated["card_view"] != view {
			t.Fatalf("合法卡片显示方式 %s 被拒绝：%v %v", view, updated, updateErr)
		}
	}
	if _, err = s.UpdatePreferences(ctx, admin.ID, map[string]any{"card_view": "detail"}); err != nil {
		t.Fatal(err)
	}
	// UpdatePreferences 对部分提交会补齐默认值，重新写回测试用的圆角值。
	if _, err = s.UpdatePreferences(ctx, admin.ID, map[string]any{"card_view": "detail", "radius": 20}); err != nil {
		t.Fatal(err)
	}
	admin, err = s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if admin.Preferences["card_view"] != "detail" || admin.Preferences["radius"] != 20 {
		t.Fatalf("落库偏好不完整：%v", admin.Preferences)
	}
}

// TestUpdateSettingsRejectsInvalidAssets 站点 Logo / favicon 必须是 files/ 下的合法文件名，favicon 仅允许 SVG。
func TestUpdateSettingsRejectsInvalidAssets(t *testing.T) {
	ctx := context.Background()
	s, _ := testStore(t)
	base := SiteSettings{SiteTitle: "Navi", SiteDescription: "离线优先的团队导航", WelcomeText: "欢迎"}
	badLogo := base
	badLogo.SiteLogo = "../secret.png"
	if err := s.UpdateSettings(ctx, badLogo); err == nil {
		t.Fatal("越界路径的站点 Logo 未被拒绝")
	}
	badFavicon := base
	badFavicon.SiteFavicon = "logo.png"
	if err := s.UpdateSettings(ctx, badFavicon); err == nil {
		t.Fatal("非 SVG 的 favicon 未被拒绝")
	}
	good := base
	good.SiteTitle = "  Navi  "
	good.SiteLogo = "abc.png"
	good.SiteFavicon = "team.svg"
	if err := s.UpdateSettings(ctx, good); err != nil {
		t.Fatalf("合法设置保存失败：%v", err)
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if settings.SiteTitle != "Navi" || settings.SiteLogo != "abc.png" || settings.SiteFavicon != "team.svg" {
		t.Fatalf("站点设置未正确规范化：%+v", settings)
	}
}
