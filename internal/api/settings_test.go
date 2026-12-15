package api

import (
	"strings"
	"testing"

	"navi/internal/store"
)

func TestPublicSiteMetadataAndRadiusPreference(t *testing.T) {
	app := newTestApp(t)
	base := app.server.URL
	anonymous := newClient(t)
	initial := decode[store.SiteSettings](t, mustCall(t, anonymous, "GET", base+"/api/public/settings", nil, 200))
	if initial.SiteTitle != "Navi" || initial.SiteDescription != "离线优先的团队导航" {
		t.Fatalf("匿名站点元数据错误：%+v", initial)
	}
	mustCall(t, anonymous, "PUT", base+"/api/settings", initial, 401)

	admin := newClient(t)
	login(t, admin, base, "admin", "admin1234")
	initial.SiteTitle = "研发导航"
	initial.SiteDescription = "研发团队常用内部系统"
	initial.SiteFavicon = "team.svg"
	mustCall(t, admin, "PUT", base+"/api/settings", initial, 200)
	updated := decode[store.SiteSettings](t, mustCall(t, anonymous, "GET", base+"/api/public/settings", nil, 200))
	if updated != initial {
		t.Fatalf("公开元数据未更新：got %+v want %+v", updated, initial)
	}

	mustCall(t, admin, "PUT", base+"/api/auth/preferences", map[string]any{"radius": 22}, 200)
	me := decode[store.User](t, mustCall(t, admin, "GET", base+"/api/auth/me", nil, 200))
	if me.Preferences["radius"] != float64(22) {
		t.Fatalf("API 圆角偏好=%v", me.Preferences["radius"])
	}
	if me.Preferences["card_view"] != "detail" {
		t.Fatalf("部分提交未补齐默认偏好：%+v", me.Preferences)
	}
	public := decode[store.PublicData](t, mustCall(t, anonymous, "GET", base+"/api/public/links", nil, 200))
	if public.Settings.SiteDescription != initial.SiteDescription || public.Preferences.Radius != 22 {
		t.Fatalf("公开数据未包含新设置：%+v", public)
	}
	// 公开接口不应下发个人偏好细节。
	raw := mustCall(t, anonymous, "GET", base+"/api/public/links", nil, 200)
	if strings.Contains(string(raw), "show_frequent") || strings.Contains(string(raw), "collapsed_groups") {
		t.Fatalf("公开接口泄露了个人偏好：%s", raw)
	}
	mustCall(t, admin, "PUT", base+"/api/auth/preferences", map[string]any{"hidden_shared_groups": "x"}, 400)
	mustCall(t, admin, "PUT", base+"/api/auth/preferences", map[string]any{"unknown_option": true}, 400)
	updated.SiteDescription = strings.Repeat("字", 201)
	mustCall(t, admin, "PUT", base+"/api/settings", updated, 400)
}
