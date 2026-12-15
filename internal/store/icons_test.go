package store

import (
	"context"
	"testing"
)

// TestFetchTokenGuardsStaleResults 过期抓取结果不应覆盖更新后的卡片。
func TestFetchTokenGuardsStaleResults(t *testing.T) {
	ctx := context.Background()
	s, userID := testStore(t)
	group, err := s.DefaultGroup(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := s.CreateLink(ctx, userID, LinkInput{GroupID: group.ID, Title: "图标测试", URL: "https://icon.example.com", Visibility: "private", IconSource: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	if link.FetchState != "pending" {
		t.Fatalf("新建卡片抓取状态=%s", link.FetchState)
	}
	token := NewFetchToken()
	if err = s.BeginFetch(ctx, link.ID, token, link.URL, link.IconKey); err != nil {
		t.Fatal(err)
	}
	stored, err := s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.FetchToken != token {
		t.Fatalf("抓取代号未记录：%q", stored.FetchToken)
	}
	// 只改标题时，进行中的抓取继续有效。
	title := "新标题"
	if _, err = s.UpdateLink(ctx, userID, link.ID, LinkPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	stored, err = s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.FetchToken != token {
		t.Fatalf("修改标题后抓取代号被作废：%q", stored.FetchToken)
	}
	// 过期代号写入不应生效。
	if err = s.UpdateFetchedIcon(ctx, link.ID, "stale-token", "", []byte("icon"), "image/png"); err != nil {
		t.Fatal(err)
	}
	stored, err = s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.FetchState != "pending" || stored.IconKey != "" {
		t.Fatalf("过期抓取结果被写入：%+v", stored)
	}
	// 改网址后旧代号作废。
	url := "https://icon2.example.com"
	if _, err = s.UpdateLink(ctx, userID, link.ID, LinkPatch{URL: &url}); err != nil {
		t.Fatal(err)
	}
	stored, err = s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.FetchToken != "" {
		t.Fatalf("改网址后旧代号仍然有效：%q", stored.FetchToken)
	}
	if err = s.UpdateFetchedIcon(ctx, link.ID, token, "", []byte("icon"), "image/png"); err != nil {
		t.Fatal(err)
	}
	stored, err = s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.FetchState != "pending" {
		t.Fatalf("旧抓取结果仍然生效：%+v", stored)
	}
}

// TestMarkFetchSkipped 关闭后台抓取时卡片不应停留在抓取中。
func TestMarkFetchSkipped(t *testing.T) {
	ctx := context.Background()
	s, userID := testStore(t)
	group, err := s.DefaultGroup(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := s.CreateLink(ctx, userID, LinkInput{GroupID: group.ID, Title: "跳过抓取", URL: "https://skip.example.com", Visibility: "private", IconSource: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.MarkFetchSkipped(ctx, link.ID); err != nil {
		t.Fatal(err)
	}
	stored, err := s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.FetchState != "done" || stored.IconSource != "letter" {
		t.Fatalf("跳过抓取后的状态错误：%+v", stored)
	}
}
