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

// TestFetchFailureKeepsExplicitIconURL 显式图标地址抓取失败后不能丢掉用户配置。
func TestFetchFailureKeepsExplicitIconURL(t *testing.T) {
	ctx := context.Background()
	s, userID := testStore(t)
	group, err := s.DefaultGroup(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := s.CreateLink(ctx, userID, LinkInput{GroupID: group.ID, Title: "图标地址", URL: "https://icons.example.com", Visibility: "private", IconSource: "url", IconKey: "https://cdn.example.com/icon.png"})
	if err != nil {
		t.Fatal(err)
	}
	if link.IconURL != "" {
		t.Fatalf("抓取完成前不应拼图标地址：%q", link.IconURL)
	}
	token := NewFetchToken()
	if err = s.BeginFetch(ctx, link.ID, token, link.URL, link.IconKey); err != nil {
		t.Fatal(err)
	}
	if err = s.MarkFetchFailed(ctx, link.ID, token); err != nil {
		t.Fatal(err)
	}
	stored, err := s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.IconSource != "url" || stored.IconKey != "https://cdn.example.com/icon.png" || stored.FetchState != "failed" {
		t.Fatalf("抓取失败后显式图标地址丢失：%+v", stored)
	}
	if stored.IconURL != "" {
		t.Fatalf("失败后图标地址应回退为空：%q", stored.IconURL)
	}
	// 关闭自动抓取只处理 auto，不应动用户显式设置的图标地址。
	if err = s.MarkFetchSkipped(ctx, link.ID); err != nil {
		t.Fatal(err)
	}
	stored, err = s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.IconSource != "url" || stored.IconKey != "https://cdn.example.com/icon.png" {
		t.Fatalf("跳过抓取误伤了显式图标地址：%+v", stored)
	}
}

// TestAutoFetchFailureFallsBackToLetter 自动抓取失败回退为字母图标，且不会把 URL 拼成图标地址。
func TestAutoFetchFailureFallsBackToLetter(t *testing.T) {
	ctx := context.Background()
	s, userID := testStore(t)
	group, err := s.DefaultGroup(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := s.CreateLink(ctx, userID, LinkInput{GroupID: group.ID, Title: "自动图标", URL: "https://auto.example.com", Visibility: "private", IconSource: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	token := NewFetchToken()
	if err = s.BeginFetch(ctx, link.ID, token, link.URL, link.IconKey); err != nil {
		t.Fatal(err)
	}
	if err = s.MarkFetchFailed(ctx, link.ID, token); err != nil {
		t.Fatal(err)
	}
	stored, err := s.Link(ctx, userID, link.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.IconSource != "auto" || stored.IconKey != "" || stored.FetchState != "failed" || stored.IconURL != "" {
		t.Fatalf("自动抓取失败后的状态错误：%+v", stored)
	}
}
