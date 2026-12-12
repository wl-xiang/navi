package store

import (
	"context"
	"testing"
)

func TestEnsureDefaultAdminSeedsExamples(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.EnsureDefaultAdmin(ctx, "admin1234"); err != nil {
		t.Fatal(err)
	}
	if err = s.EnsureDefaultAdmin(ctx, "admin1234"); err != nil {
		t.Fatal(err)
	}
	admin, err := s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	links, err := s.Links(ctx, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 3 {
		t.Fatalf("样例卡片数量=%d", len(links))
	}
	want := map[string]string{"百度": "https://www.baidu.com", "微软Bing Search": "https://www.bing.com", "Google Search": "https://www.google.com"}
	for _, link := range links {
		if want[link.Title] != link.URL {
			t.Errorf("样例卡片错误：%+v", link)
		}
		if link.IconSource != "title" || link.Port != "443" {
			t.Errorf("样例图标或端口错误：%+v", link)
		}
		delete(want, link.Title)
	}
	if len(want) != 0 {
		t.Fatalf("缺少样例：%v", want)
	}
}

func TestEffectivePort(t *testing.T) {
	cases := map[string]string{"https://example.com/path": "443", "http://example.com": "80", "http://localhost:3000": "3000"}
	for raw, want := range cases {
		if got := effectivePort(raw); got != want {
			t.Errorf("effectivePort(%q)=%q want %q", raw, got, want)
		}
	}
}
