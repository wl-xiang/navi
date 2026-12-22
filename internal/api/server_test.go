package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"navi/internal/config"
	"navi/internal/store"
)

type testApp struct {
	server *httptest.Server
	store  *store.Store
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	s, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.EnsureDefaultAdmin(context.Background(), "admin1234"); err != nil {
		t.Fatal(err)
	}
	adminUser, err := s.UserByName(context.Background(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	seeded, err := s.Links(context.Background(), adminUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range seeded {
		if err = s.DeleteLink(context.Background(), adminUser.ID, link.ID); err != nil {
			t.Fatal(err)
		}
		if err = s.PurgeTrash(context.Background(), adminUser.ID, link.ID, "link"); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Config{SessionHours: 168, IconFetch: false}
	server := httptest.NewServer(NewServer(s, cfg))
	app := &testApp{server: server, store: s}
	t.Cleanup(func() { server.Close(); s.Close() })
	return app
}
func newClient(t *testing.T) *http.Client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: 20 * time.Second}
}
func call(t *testing.T, client *http.Client, method, url string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, raw
}
func mustCall(t *testing.T, client *http.Client, method, url string, body any, want int) []byte {
	t.Helper()
	status, raw := call(t, client, method, url, body)
	if status != want {
		t.Fatalf("%s %s: got %d want %d: %s", method, url, status, want, raw)
	}
	return raw
}
func login(t *testing.T, client *http.Client, base, username, password string) {
	t.Helper()
	mustCall(t, client, "POST", base+"/api/auth/login", map[string]string{"username": username, "password": password}, 200)
}
func decode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}
func linkID(t *testing.T, raw []byte) int64 {
	return decode[struct {
		Link store.Link `json:"link"`
	}](t, raw).Link.ID
}

func TestNavigationContracts(t *testing.T) {
	app := newTestApp(t)
	base := app.server.URL
	anonymous := newClient(t)
	mustCall(t, anonymous, "GET", base+"/api/links", nil, 401)
	admin := newClient(t)
	mustCall(t, admin, "POST", base+"/api/auth/login", map[string]string{"username": "admin", "password": "bad-password"}, 401)
	login(t, admin, base, "admin", "admin1234")
	me := decode[store.User](t, mustCall(t, admin, "GET", base+"/api/auth/me", nil, 200))
	if !me.PasswordIsDefault || me.Role != "admin" {
		t.Fatalf("默认管理员状态错误：%+v", me)
	}
	groupRaw := mustCall(t, admin, "POST", base+"/api/groups", map[string]any{"name": "开发工具", "parent_id": 0}, 201)
	group := decode[store.Group](t, groupRaw)
	child := decode[store.Group](t, mustCall(t, admin, "POST", base+"/api/groups", map[string]any{"name": "前端", "parent_id": group.ID}, 201))
	mustCall(t, admin, "POST", base+"/api/groups", map[string]any{"name": "第三级", "parent_id": child.ID}, 400)
	mustCall(t, admin, "PATCH", fmt.Sprintf("%s/api/groups/%d", base, child.ID), map[string]any{"parent_id": 0}, 200)
	mustCall(t, admin, "PATCH", fmt.Sprintf("%s/api/groups/%d", base, child.ID), map[string]any{"parent_id": group.ID}, 200)
	publicRaw := mustCall(t, admin, "POST", base+"/api/links", map[string]any{"group_id": group.ID, "title": "Go", "url": "go.dev/doc", "visibility": "public", "icon_source": "letter"}, 201)
	publicID := linkID(t, publicRaw)
	createdPublic := decode[struct {
		Link store.Link `json:"link"`
	}](t, publicRaw)
	if createdPublic.Link.Port != "443" {
		t.Fatalf("默认 HTTPS 端口=%s", createdPublic.Link.Port)
	}
	groupedRaw := mustCall(t, admin, "POST", base+"/api/links", map[string]any{"group_id": group.ID, "title": "GitHub", "url": "https://github.com", "visibility": "grouped", "icon_source": "letter"}, 201)
	groupedID := linkID(t, groupedRaw)
	privateRaw := mustCall(t, admin, "POST", base+"/api/links", map[string]any{"group_id": group.ID, "title": "Private", "url": "https://private.example.com", "visibility": "private", "icon_source": "title"}, 201)
	privateID := linkID(t, privateRaw)
	createdPrivate := decode[struct {
		Link store.Link `json:"link"`
	}](t, privateRaw)
	if createdPrivate.Link.IconSource != "title" {
		t.Fatalf("标题首字来源未保存：%s", createdPrivate.Link.IconSource)
	}
	public := decode[store.PublicData](t, mustCall(t, anonymous, "GET", base+"/api/public/links", nil, 200))
	if len(public.Groups) != 1 || len(public.Groups[0].Links) != 1 || public.Groups[0].Links[0].ID != publicID {
		t.Fatalf("公开页泄露或遗漏卡片：%+v", public)
	}
	mustCall(t, anonymous, "POST", base+fmt.Sprintf("/api/public/links/%d/visit", publicID), nil, 200)
	mustCall(t, anonymous, "POST", base+fmt.Sprintf("/api/public/links/%d/visit", privateID), nil, 404)
	ownedLinks := decode[[]store.Link](t, mustCall(t, admin, "GET", base+"/api/links", nil, 200))
	for _, link := range ownedLinks {
		if link.ID == publicID && link.ClickCount != 1 {
			t.Fatalf("公开点击统计=%d", link.ClickCount)
		}
	}
	userRaw := mustCall(t, admin, "POST", base+"/api/users", map[string]string{"username": "member", "display_name": "成员", "password": "member1234"}, 201)
	memberUser := decode[store.User](t, userRaw)
	mustCall(t, admin, "PUT", fmt.Sprintf("%s/api/groups/%d/members", base, group.ID), map[string]any{"user_ids": []int64{memberUser.ID}}, 200)
	member := newClient(t)
	login(t, member, base, "member", "member1234")
	memberGroups := decode[struct {
		Owned  []store.Group       `json:"owned"`
		Shared []store.SharedGroup `json:"shared"`
	}](t, mustCall(t, member, "GET", base+"/api/groups", nil, 200))
	if len(memberGroups.Shared) != 1 || len(memberGroups.Shared[0].Links) != 2 {
		t.Fatalf("共享可见范围错误：%+v", memberGroups.Shared)
	}
	for _, link := range memberGroups.Shared[0].Links {
		if link.ID == privateID {
			t.Fatal("成员看到了私有卡片")
		}
	}
	mustCall(t, member, "PATCH", base+fmt.Sprintf("/api/links/%d", publicID), map[string]string{"title": "越权修改"}, 404)
	mustCall(t, member, "POST", base+"/api/links/batch-update", map[string]any{"ids": []int64{publicID}, "visibility": "private"}, 404)
	mustCall(t, member, "POST", base+"/api/links/batch-delete", map[string]any{"ids": []int64{publicID}}, 404)
	saved := decode[store.Link](t, mustCall(t, member, "POST", base+fmt.Sprintf("/api/links/%d/save", groupedID), map[string]int64{"group_id": memberGroups.Owned[0].ID}, 201))
	if saved.Visibility != "private" || saved.UserID != memberUser.ID {
		t.Fatal("收藏卡片归属或默认可见范围错误")
	}
	memberPublic := decode[struct {
		Link store.Link `json:"link"`
	}](t, mustCall(t, member, "POST", base+"/api/links", map[string]any{"group_id": memberGroups.Owned[0].ID, "title": "成员公开", "url": "https://member.example.com", "visibility": "public", "icon_source": "letter"}, 201))
	_ = memberPublic
	mustCall(t, admin, "PATCH", fmt.Sprintf("%s/api/users/%d", base, memberUser.ID), map[string]bool{"disabled": true}, 200)
	mustCall(t, member, "GET", base+"/api/auth/me", nil, 401)
	public = decode[store.PublicData](t, mustCall(t, anonymous, "GET", base+"/api/public/links", nil, 200))
	for _, item := range public.Groups {
		for _, link := range item.Links {
			if link.Title == "成员公开" {
				t.Fatal("被禁用用户的公开卡片仍显示")
			}
		}
	}
	// 公开接口只下发最小字段，不应包含归属用户、访问统计等内部信息。
	publicMinimalRaw := string(mustCall(t, anonymous, "GET", base+"/api/public/links", nil, 200))
	for _, field := range []string{"click_count", "last_opened_at", "user_id", "sort_key", "check_state"} {
		if containsField(publicMinimalRaw, field) {
			t.Fatalf("公开卡片泄露字段 %s：%s", field, publicMinimalRaw)
		}
	}
	mustCall(t, admin, "DELETE", fmt.Sprintf("%s/api/users/%d", base, me.ID), nil, 400)
	mustCall(t, admin, "DELETE", fmt.Sprintf("%s/api/users/%d", base, memberUser.ID), nil, 200)
	mustCall(t, member, "POST", base+"/api/auth/login", map[string]string{"username": "member", "password": "member1234"}, 401)
	mustCall(t, admin, "DELETE", base+fmt.Sprintf("/api/links/%d", privateID), nil, 200)
	trash := decode[[]store.TrashItem](t, mustCall(t, admin, "GET", base+"/api/trash", nil, 200))
	if len(trash) != 1 || trash[0].ID != privateID {
		t.Fatalf("回收站缺少卡片：%+v", trash)
	}
	mustCall(t, admin, "POST", base+"/api/trash/restore", map[string]any{"ids": []int64{privateID}, "kind": "link"}, 200)
	restoredLinks := decode[[]store.Link](t, mustCall(t, admin, "GET", base+"/api/links", nil, 200))
	foundPrivate := false
	for _, link := range restoredLinks {
		if link.ID == privateID {
			foundPrivate = true
		}
	}
	if !foundPrivate {
		t.Fatal("回收站恢复后卡片未回到列表")
	}
	exported := mustCall(t, admin, "GET", base+"/api/links/export", nil, 200)
	var export store.ExportData
	if err := json.Unmarshal(exported, &export); err != nil || len(export.Links) != 3 {
		t.Fatalf("JSON 导出错误：%v %+v", err, export)
	}
	html := string(mustCall(t, admin, "GET", base+"/api/links/export.html", nil, 200))
	if !strings.Contains(html, "开发工具") || !strings.Contains(html, "前端") {
		t.Fatal("书签 HTML 缺少分组或子分组")
	}
	badOrigin, _ := http.NewRequest("POST", base+"/api/groups", strings.NewReader(`{"name":"bad"}`))
	badOrigin.Header.Set("Origin", "https://attacker.example")
	badOrigin.Header.Set("Content-Type", "application/json")
	resp, err := admin.Do(badOrigin)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("跨来源写请求状态=%d", resp.StatusCode)
	}
}

func TestGroupTrashAndBatch(t *testing.T) {
	app := newTestApp(t)
	admin := newClient(t)
	login(t, admin, app.server.URL, "admin", "admin1234")
	group := decode[store.Group](t, mustCall(t, admin, "POST", app.server.URL+"/api/groups", map[string]any{"name": "回收测试", "parent_id": 0}, 201))
	first := linkID(t, mustCall(t, admin, "POST", app.server.URL+"/api/links", map[string]any{"group_id": group.ID, "title": "第一张", "url": "https://one.example.com", "icon_source": "letter"}, 201))
	second := linkID(t, mustCall(t, admin, "POST", app.server.URL+"/api/links", map[string]any{"group_id": group.ID, "title": "第二张", "url": "https://two.example.com", "icon_source": "letter"}, 201))
	mustCall(t, admin, "POST", app.server.URL+"/api/links/batch-update", map[string]any{"ids": []int64{first, second}, "visibility": "public"}, 200)
	mustCall(t, admin, "PUT", fmt.Sprintf("%s/api/groups/%d/links/order", app.server.URL, group.ID), map[string]any{"ids": []int64{second, first}}, 200)
	links := decode[[]store.Link](t, mustCall(t, admin, "GET", app.server.URL+"/api/links", nil, 200))
	if links[0].ID != second || links[0].Visibility != "public" {
		t.Fatalf("批量修改或排序未生效：%+v", links)
	}
	mustCall(t, admin, "DELETE", fmt.Sprintf("%s/api/groups/%d?move_links=false", app.server.URL, group.ID), nil, 200)
	public := decode[store.PublicData](t, mustCall(t, newClient(t), "GET", app.server.URL+"/api/public/links", nil, 200))
	if len(public.Groups) != 0 {
		t.Fatal("回收站中的公开卡片仍可访问")
	}
	mustCall(t, admin, "POST", app.server.URL+"/api/trash/restore", map[string]any{"ids": []int64{group.ID}, "kind": "group"}, 200)
	links = decode[[]store.Link](t, mustCall(t, admin, "GET", app.server.URL+"/api/links", nil, 200))
	if len(links) != 2 {
		t.Fatalf("恢复分组后卡片数量=%d", len(links))
	}
	mustCall(t, admin, "DELETE", fmt.Sprintf("%s/api/groups/%d?move_links=true", app.server.URL, group.ID), nil, 200)
	links = decode[[]store.Link](t, mustCall(t, admin, "GET", app.server.URL+"/api/links", nil, 200))
	groups := decode[struct {
		Owned []store.Group `json:"owned"`
	}](t, mustCall(t, admin, "GET", app.server.URL+"/api/groups", nil, 200))
	if len(groups.Owned) != 1 || groups.Owned[0].Name != "未分组" || len(links) != 2 || links[0].GroupID != groups.Owned[0].ID {
		t.Fatal("删除分组时未正确保留卡片")
	}
}

func TestBackupRestore(t *testing.T) {
	app := newTestApp(t)
	admin := newClient(t)
	login(t, admin, app.server.URL, "admin", "admin1234")
	mustCall(t, admin, "POST", app.server.URL+"/api/groups", map[string]any{"name": "备份分组", "parent_id": 0}, 201)
	archive := mustCall(t, admin, "POST", app.server.URL+"/api/backup", nil, 200)
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil || len(reader.File) == 0 {
		t.Fatalf("备份不是有效 zip：%v", err)
	}
	found := false
	for _, file := range reader.File {
		if file.Name == "navi.db" {
			found = true
		}
	}
	if !found {
		t.Fatal("备份缺少数据库")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("password", "admin1234")
	part, err := writer.CreateFormFile("file", "backup.zip")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(archive)
	writer.Close()
	req, _ := http.NewRequest("POST", app.server.URL+"/api/restore", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := admin.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("恢复失败：%d %s", resp.StatusCode, raw)
	}
	mustCall(t, admin, "GET", app.server.URL+"/api/auth/me", nil, 401)
	login(t, admin, app.server.URL, "admin", "admin1234")
	groups := decode[struct {
		Owned []store.Group `json:"owned"`
	}](t, mustCall(t, admin, "GET", app.server.URL+"/api/groups", nil, 200))
	found = false
	for _, g := range groups.Owned {
		if g.Name == "备份分组" {
			found = true
		}
	}
	if !found {
		t.Fatal("恢复后数据缺失")
	}
}

// TestLoginLockoutIsAtomic 连续失败 5 次后即使密码正确也先被锁定，防止并发尝试绕过上限。
func TestLoginLockoutIsAtomic(t *testing.T) {
	app := newTestApp(t)
	base := app.server.URL
	client := newClient(t)
	for i := 0; i < 5; i++ {
		mustCall(t, client, "POST", base+"/api/auth/login", map[string]string{"username": "admin", "password": "wrong-password"}, 401)
	}
	mustCall(t, client, "POST", base+"/api/auth/login", map[string]string{"username": "admin", "password": "admin1234"}, 429)
}

// TestUnknownAPIRouteAndFaviconRedirect 未匹配的 /api/ 路径返回 JSON 404，/favicon.ico 重定向到站点 SVG 图标。
func TestUnknownAPIRouteAndFaviconRedirect(t *testing.T) {
	app := newTestApp(t)
	base := app.server.URL
	anonymous := newClient(t)
	raw := mustCall(t, anonymous, "GET", base+"/api/does-not-exist", nil, 404)
	if !containsField(string(raw), "not_found") {
		t.Fatalf("未知接口未返回 JSON 错误：%s", raw)
	}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.Get(base + "/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMovedPermanently || resp.Header.Get("Location") != "/favicon.svg" {
		t.Fatalf("/favicon.ico 响应错误：%d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}
