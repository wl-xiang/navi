package store

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckLinksStatusRules(t *testing.T) {
	ctx := context.Background()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.EnsureDefaultAdmin(ctx, "admin1234"); err != nil {
		t.Fatal(err)
	}
	user, err := s.UserByName(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	group, err := s.DefaultGroup(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, "DELETE FROM links WHERE user_id=?", user.ID); err != nil {
		t.Fatal(err)
	}
	statuses := map[string]int{"/ok": 200, "/unauthorized": 401, "/forbidden": 403, "/server": 500, "/missing": 404, "/gone": 410}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(statuses[r.URL.Path]) }))
	defer target.Close()
	ids := map[string]int64{}
	for path := range statuses {
		link, _, createErr := s.CreateLink(ctx, user.ID, LinkInput{GroupID: group.ID, Title: path, URL: target.URL + path, Visibility: "private", IconSource: "letter"})
		if createErr != nil {
			t.Fatal(createErr)
		}
		ids[path] = link.ID
	}
	total, failed, err := CheckLinks(ctx, s, user.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if total != len(statuses) || failed != 2 {
		t.Fatalf("total=%d failed=%d", total, failed)
	}
	links, err := s.Links(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range links {
		for path, id := range ids {
			if link.ID != id {
				continue
			}
			want := "ok"
			if path == "/missing" {
				want = "not_found"
			}
			if path == "/gone" {
				want = "not_found"
			}
			if link.CheckState != want {
				t.Errorf("%s state=%s want=%s", path, link.CheckState, want)
			}
			if want == "ok" && link.LatencyMs < 0 {
				t.Errorf("%s 延迟未记录：%d", path, link.LatencyMs)
			}
			if want != "ok" && link.LatencyMs != -1 {
				t.Errorf("%s 失败延迟应为 -1，实际 %d", path, link.LatencyMs)
			}
		}
	}

	probed, err := ProbeLinks(ctx, s, user.ID, []int64{ids["/ok"], ids["/missing"]})
	if err != nil {
		t.Fatal(err)
	}
	if len(probed) != 2 {
		t.Fatalf("probe len=%d", len(probed))
	}
	if probed[0].ID != ids["/ok"] || probed[0].CheckState != "ok" || probed[0].LatencyMs < 0 {
		t.Fatalf("probe ok=%+v", probed[0])
	}
	if probed[1].ID != ids["/missing"] || probed[1].CheckState != "not_found" || probed[1].LatencyMs != -1 {
		t.Fatalf("probe missing=%+v", probed[1])
	}
	other, err := s.CreateUser(ctx, "other", "Other", "password123")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ProbeLinks(ctx, s, other.ID, []int64{ids["/ok"]}); err != ErrNotFound {
		t.Fatalf("越权探测错误=%v", err)
	}
}
