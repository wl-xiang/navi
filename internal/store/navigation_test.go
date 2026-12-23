package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func testStore(t *testing.T) (*Store, int64) {
	t.Helper()
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.EnsureDefaultAdmin(ctx, "admin1234"); err != nil {
		t.Fatal(err)
	}
	user, err := s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	return s, user.ID
}

// TestRenameKeepsGroupOrder 重命名顶层分组不应改变排序位置。
func TestRenameKeepsGroupOrder(t *testing.T) {
	ctx := context.Background()
	s, userID := testStore(t)
	first, err := s.CreateGroup(ctx, userID, "工具", 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateGroup(ctx, userID, "文档", 0)
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.groupOwned(ctx, first.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	renamed := "常用工具"
	if _, err = s.UpdateGroup(ctx, userID, first.ID, GroupPatch{Name: &renamed}); err != nil {
		t.Fatal(err)
	}
	after, err := s.groupOwned(ctx, first.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if after.SortKey != before.SortKey {
		t.Fatalf("重命名改变了排序：%d -> %d", before.SortKey, after.SortKey)
	}
	if after.ParentID != before.ParentID {
		t.Fatalf("重命名改变了上级分组：%d -> %d", before.ParentID, after.ParentID)
	}
	other, err := s.groupOwned(ctx, second.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	if other.SortKey <= after.SortKey {
		t.Fatalf("分组顺序异常：%d %d", after.SortKey, other.SortKey)
	}
}

// TestSharedSubGroupVisibility 子分组卡片沿用顶层分组成员，收藏与访问统计都应通过。
func TestSharedSubGroupVisibility(t *testing.T) {
	ctx := context.Background()
	s, ownerID := testStore(t)
	member, err := s.CreateUser(ctx, "member", "成员", "member1234")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := s.CreateGroup(ctx, ownerID, "共享组", 0)
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreateGroup(ctx, ownerID, "子组", parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReplaceMembers(ctx, ownerID, parent.ID, []int64{member.ID}); err != nil {
		t.Fatal(err)
	}
	link, _, err := s.CreateLink(ctx, ownerID, LinkInput{GroupID: child.ID, Title: "子组卡片", URL: "https://child.example.com", Visibility: "grouped", IconSource: "letter"})
	if err != nil {
		t.Fatal(err)
	}
	shared, err := s.sharedLinks(ctx, member.ID, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range shared {
		if item.ID == link.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("成员看不到子分组卡片")
	}
	if err = s.VisitLink(ctx, member.ID, link.ID); err != nil {
		t.Fatalf("子分组卡片访问统计失败：%v", err)
	}
	target, err := s.DefaultGroup(ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.SaveSharedLink(ctx, member.ID, link.ID, target.ID)
	if err != nil {
		t.Fatalf("收藏子分组卡片失败：%v", err)
	}
	if saved.UserID != member.ID || saved.Visibility != "private" {
		t.Fatalf("收藏结果错误：%+v", saved)
	}
}

// TestImportRejectsInvalidRecords 导入不能绕过正常卡片的校验规则。
func TestImportRejectsInvalidRecords(t *testing.T) {
	ctx := context.Background()
	s, userID := testStore(t)
	long := make([]rune, 250)
	for i := range long {
		long[i] = '长'
	}
	payload := ExportData{Version: 1, Links: []ExportLink{{Title: string(long), URL: "https://toolong.example.com", Visibility: "private", IconSource: "letter"}}}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Import(ctx, userID, raw); err == nil {
		t.Fatal("超长标题的导入未被拒绝")
	}
	payload = ExportData{Version: 1, Links: []ExportLink{{Title: "正常", URL: "https://ok.example.com", Visibility: "secret", IconSource: "letter"}}}
	raw, err = json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Import(ctx, userID, raw); err == nil {
		t.Fatal("非法可见范围的导入未被拒绝")
	}
	payload = ExportData{Version: 1, Links: []ExportLink{{Title: "正常", URL: "https://ok.example.com", Visibility: "private", IconSource: "letter"}}}
	raw, err = json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Import(ctx, userID, raw)
	if err != nil {
		t.Fatalf("合法导入失败：%v", err)
	}
	if result.Links != 1 {
		t.Fatalf("导入数量=%d", result.Links)
	}
}

// TestImportSkipsInvalidBookmarks 浏览器书签里的非法地址只跳过，不应让整份导入失败。
func TestImportSkipsInvalidBookmarks(t *testing.T) {
	ctx := context.Background()
	s, userID := testStore(t)
	html := `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p>
<DT><H3>工具</H3>
<DL><p>
<DT><A HREF="https://ok.example.com">正常</A>
<DT><A HREF="javascript:alert(1)">脚本</A>
<DT><A HREF="chrome://settings">内部页</A>
<DT><A HREF="https://second.example.com">第二条</A>
</DL><p>
<DT><A HREF="about:blank">顶层非法</A>
</DL><p>`
	result, err := s.Import(ctx, userID, []byte(html))
	if err != nil {
		t.Fatalf("含非法书签的导入不应整体失败：%v", err)
	}
	if result.Links != 2 || result.Skipped != 3 {
		t.Fatalf("导入结果=%+v，期望 2 条有效、3 条跳过", result)
	}
	links, err := s.Links(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	imported := 0
	for _, l := range links {
		if strings.Contains(l.URL, ".example.com") {
			imported++
		}
	}
	if imported != 2 {
		t.Fatalf("实际落库导入卡片数=%d", imported)
	}
}

// TestMoveLinkIsAtomic 移动卡片后源分组与目标分组排序都要落库。
func TestMoveLinkIsAtomic(t *testing.T) {
	ctx := context.Background()
	s, userID := testStore(t)
	source, err := s.CreateGroup(ctx, userID, "源", 0)
	if err != nil {
		t.Fatal(err)
	}
	target, err := s.CreateGroup(ctx, userID, "目标", 0)
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := s.CreateLink(ctx, userID, LinkInput{GroupID: source.ID, Title: "第一张", URL: "https://one.example.com", IconSource: "letter"})
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := s.CreateLink(ctx, userID, LinkInput{GroupID: source.ID, Title: "第二张", URL: "https://two.example.com", IconSource: "letter"})
	if err != nil {
		t.Fatal(err)
	}
	third, _, err := s.CreateLink(ctx, userID, LinkInput{GroupID: target.ID, Title: "第三张", URL: "https://three.example.com", IconSource: "letter"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.MoveLink(ctx, userID, second.ID, target.ID, 0); err != nil {
		t.Fatal(err)
	}
	links, err := s.Links(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	positions := map[int64]int{}
	for index, link := range links {
		positions[link.ID] = index
	}
	if positions[second.ID] > positions[third.ID] {
		t.Fatal("移动后的卡片没有排在目标位置")
	}
	moved, err := s.Link(ctx, userID, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if moved.GroupID != target.ID {
		t.Fatalf("卡片所属分组=%d", moved.GroupID)
	}
	remaining, err := s.Link(ctx, userID, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if remaining.GroupID != source.ID {
		t.Fatal("源分组卡片被误改")
	}
	if err = s.MoveLink(ctx, userID, second.ID, target.ID, 99); err != nil {
		t.Fatal(err)
	}
}

// TestMigrationsAreRecordedByRunner 迁移版本由运行器统一记录，重复启动不会重复执行。
func TestMigrationsAreRecordedByRunner(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.EnsureDefaultAdmin(context.Background(), "admin1234"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var count int
	if err = reopened.db.QueryRow("SELECT count(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 5 {
		t.Fatalf("迁移版本记录数=%d", count)
	}
	var token string
	if err = reopened.db.QueryRow("SELECT fetch_token FROM links LIMIT 1").Scan(&token); err != nil {
		t.Fatal(err)
	}
	var favorites int
	if err = reopened.db.QueryRow("SELECT count(*) FROM link_favorites").Scan(&favorites); err != nil {
		t.Fatalf("收藏表未创建：%v", err)
	}
}

// TestFavoritesAndBatchSaveShared 收藏对自有卡片和共享卡片都生效，共享卡片可批量添加到自己的分组或未分组。
func TestFavoritesAndBatchSaveShared(t *testing.T) {
	ctx := context.Background()
	s, ownerID := testStore(t)
	member, err := s.CreateUser(ctx, "member", "成员", "member1234")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := s.CreateGroup(ctx, ownerID, "共享组", 0)
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreateGroup(ctx, ownerID, "子组", parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ReplaceMembers(ctx, ownerID, parent.ID, []int64{member.ID}); err != nil {
		t.Fatal(err)
	}
	first, _, err := s.CreateLink(ctx, ownerID, LinkInput{GroupID: parent.ID, Title: "共享一", URL: "https://first.example.com", Visibility: "grouped", IconSource: "letter"})
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := s.CreateLink(ctx, ownerID, LinkInput{GroupID: child.ID, Title: "共享二", URL: "https://second.example.com", Visibility: "public", IconSource: "letter"})
	if err != nil {
		t.Fatal(err)
	}
	myGroup, err := s.CreateGroup(ctx, member.ID, "我的分组", 0)
	if err != nil {
		t.Fatal(err)
	}
	mine, _, err := s.CreateLink(ctx, member.ID, LinkInput{GroupID: myGroup.ID, Title: "自己的", URL: "https://mine.example.com", Visibility: "private", IconSource: "letter"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetFavorite(ctx, member.ID, mine.ID, true); err != nil {
		t.Fatalf("收藏自己的卡片失败：%v", err)
	}
	if err = s.SetFavorite(ctx, member.ID, first.ID, true); err != nil {
		t.Fatalf("收藏共享卡片失败：%v", err)
	}
	if err = s.SetFavorite(ctx, member.ID, second.ID, true); err != nil {
		t.Fatalf("收藏子分组共享卡片失败：%v", err)
	}
	owned, err := s.Links(ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range owned {
		if item.ID == mine.ID && !item.Favorite {
			t.Fatal("自己的卡片收藏标记丢失")
		}
		if item.ID != mine.ID && item.Favorite {
			t.Fatal("其他卡片被误标为收藏")
		}
	}
	shared, err := s.sharedLinks(ctx, member.ID, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range shared {
		if !item.Favorite {
			t.Fatalf("共享卡片收藏标记丢失：%+v", item)
		}
	}
	if err = s.SetFavorite(ctx, member.ID, first.ID, false); err != nil {
		t.Fatal(err)
	}
	updated, err := s.sharedLinks(ctx, member.ID, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range updated {
		if item.ID == first.ID && item.Favorite {
			t.Fatal("取消收藏未生效")
		}
		if item.ID == second.ID && !item.Favorite {
			t.Fatal("其他共享卡片收藏状态被误改")
		}
	}
	// 收藏不存在的卡片应被拒绝。
	if err = s.SetFavorite(ctx, member.ID, 999999, true); err == nil {
		t.Fatal("收藏不存在的卡片未被拒绝")
	}
	// 批量添加到自己的普通分组。
	created, err := s.SaveSharedLinks(ctx, member.ID, []int64{first.ID, second.ID, first.ID}, myGroup.ID)
	if err != nil || len(created) != 2 {
		t.Fatalf("批量添加失败：saved=%d err=%v", len(created), err)
	}
	// 批量添加到未分组栏目。
	ungrouped, err := s.DefaultGroup(ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	created, err = s.SaveSharedLinks(ctx, member.ID, []int64{first.ID}, ungrouped.ID)
	if err != nil || len(created) != 1 {
		t.Fatalf("添加到未分组失败：saved=%d err=%v", len(created), err)
	}
	copied, err := s.Links(ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	inGroup, inUngrouped := 0, 0
	for _, item := range copied {
		if item.UserID != member.ID {
			t.Fatalf("复制卡片归属错误：%+v", item)
		}
		if item.GroupID == myGroup.ID && item.Visibility == "private" {
			inGroup++
		}
		if item.GroupID == ungrouped.ID && item.Visibility == "private" {
			inUngrouped++
		}
	}
	if inGroup < 3 || inUngrouped != 1 {
		t.Fatalf("批量添加结果错误：group=%d ungrouped=%d", inGroup, inUngrouped)
	}
	// 不能把共享卡片添加到不属于自己的分组。
	if _, err = s.SaveSharedLinks(ctx, member.ID, []int64{first.ID}, parent.ID); err == nil {
		t.Fatal("添加到他人分组未被拒绝")
	}
}
