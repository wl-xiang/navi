package api

import (
	"fmt"
	"testing"

	"navi/internal/store"
)

// TestMoveLinkEndpoint 跨组拖拽通过单个接口完成，服务端一次提交两侧排序。
func TestMoveLinkEndpoint(t *testing.T) {
	app := newTestApp(t)
	base := app.server.URL
	admin := newClient(t)
	login(t, admin, base, "admin", "admin1234")
	source := decode[store.Group](t, mustCall(t, admin, "POST", base+"/api/groups", map[string]any{"name": "源分组", "parent_id": 0}, 201))
	target := decode[store.Group](t, mustCall(t, admin, "POST", base+"/api/groups", map[string]any{"name": "目标分组", "parent_id": 0}, 201))
	first := linkID(t, mustCall(t, admin, "POST", base+"/api/links", map[string]any{"group_id": source.ID, "title": "第一张", "url": "https://one.example.com", "icon_source": "letter"}, 201))
	second := linkID(t, mustCall(t, admin, "POST", base+"/api/links", map[string]any{"group_id": source.ID, "title": "第二张", "url": "https://two.example.com", "icon_source": "letter"}, 201))
	mustCall(t, admin, "POST", base+"/api/links/move", map[string]any{"link_id": second, "group_id": target.ID, "target_index": 0}, 200)
	links := decode[[]store.Link](t, mustCall(t, admin, "GET", base+"/api/links", nil, 200))
	moved := false
	for _, link := range links {
		if link.ID == second && link.GroupID != target.ID {
			t.Fatalf("卡片未移动：%+v", link)
		}
		if link.ID == second {
			moved = true
		}
	}
	if !moved {
		t.Fatal("移动后找不到卡片")
	}
	mustCall(t, admin, "POST", base+"/api/links/move", map[string]any{"link_id": second, "group_id": target.ID, "target_index": 0}, 200)
	// 目标分组必须存在且归属当前用户。
	mustCall(t, admin, "POST", base+"/api/links/move", map[string]any{"link_id": second, "group_id": 999999, "target_index": 0}, 400)
	mustCall(t, admin, "GET", base+"/api/links", nil, 200)
	_ = first
}

// TestMemberAndSearchResponsesAreMinimal 成员与用户搜索只返回公开字段。
func TestMemberAndSearchResponsesAreMinimal(t *testing.T) {
	app := newTestApp(t)
	base := app.server.URL
	admin := newClient(t)
	login(t, admin, base, "admin", "admin1234")
	group := decode[store.Group](t, mustCall(t, admin, "POST", base+"/api/groups", map[string]any{"name": "成员组", "parent_id": 0}, 201))
	mustCall(t, admin, "POST", base+"/api/users", map[string]string{"username": "member", "display_name": "成员", "password": "member1234"}, 201)
	raw := mustCall(t, admin, "GET", fmt.Sprintf("%s/api/users/search?q=member", base), nil, 200)
	if len(raw) == 0 {
		t.Fatal("用户搜索没有结果")
	}
	for _, field := range []string{"preferences", "password_is_default", "role", "disabled"} {
		if containsField(string(raw), field) {
			t.Fatalf("用户搜索泄露字段 %s：%s", field, raw)
		}
	}
	members := mustCall(t, admin, "GET", fmt.Sprintf("%s/api/groups/%d/members", base, group.ID), nil, 200)
	for _, field := range []string{"preferences", "password_is_default", "role"} {
		if containsField(string(members), field) {
			t.Fatalf("成员列表泄露字段 %s：%s", field, members)
		}
	}
}

func containsField(raw, field string) bool {
	return len(raw) > 0 && len(field) > 0 && (indexOf(raw, "\""+field+"\"") >= 0)
}

func indexOf(raw, needle string) int {
	for i := 0; i+len(needle) <= len(raw); i++ {
		if raw[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
