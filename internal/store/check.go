package store

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// CheckLinks 测试当前用户自己的全部卡片，记录检查状态与最近一次延迟（毫秒）。
func CheckLinks(ctx context.Context, s *Store, userID int64, progress func(Link)) (int, int, error) {
	links, err := s.LinksToCheck(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	client := newCheckClient()
	jobs := make(chan Link)
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := 0
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for link := range jobs {
				state, latency := probeURL(ctx, client, link.URL)
				checkedAt, _ := s.UpdateCheckState(ctx, link.ID, state, latency)
				link.CheckState = state
				link.LatencyMs = latency
				link.CheckedAt = checkedAt
				if progress != nil {
					progress(link)
				}
				if state != "ok" {
					mu.Lock()
					failed++
					mu.Unlock()
				}
			}
		}()
	}
	for _, link := range links {
		select {
		case jobs <- link:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return len(links), failed, ctx.Err()
		}
	}
	close(jobs)
	wg.Wait()
	return len(links), failed, nil
}

func newCheckClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

// probeURL 只等待响应头返回即计时；404/410 记为 not_found，其余网络/请求错误记为 unreachable。
func probeURL(ctx context.Context, client *http.Client, target string) (string, int) {
	start := time.Now()
	state := "ok"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "unreachable", -1
	}
	resp, err := client.Do(req)
	if err != nil {
		return "unreachable", -1
	}
	resp.Body.Close()
	if resp.StatusCode == 404 || resp.StatusCode == 410 {
		state = "not_found"
	}
	if state != "ok" {
		return state, -1
	}
	latency := int(time.Since(start).Milliseconds())
	if latency < 0 {
		latency = 0
	}
	return state, latency
}

// accessibleLinksByIDs 返回当前用户可访问的卡片：自己未删除的卡片，以及共享分组内可见的卡片。
func (s *Store) accessibleLinksByIDs(ctx context.Context, userID int64, ids []int64) ([]Link, error) {
	if len(ids) == 0 {
		return []Link{}, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids)+1)
	args = append(args, userID)
	for _, id := range ids {
		args = append(args, id)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ownRows, err := s.db.QueryContext(ctx, "SELECT "+linkColumns+" FROM links WHERE user_id=? AND deleted_at='' AND id IN("+placeholders+")", args...)
	if err != nil {
		return nil, err
	}
	own, err := scanLinks(ownRows)
	if err != nil {
		return nil, err
	}
	sharedRows, err := s.db.QueryContext(ctx, "SELECT "+linkColumnsL+" FROM links l JOIN groups g ON g.id=l.group_id JOIN group_members gm ON gm.group_id=("+sharedRootExpr+") WHERE gm.user_id=? AND l.visibility IN('grouped','public') AND l.deleted_at='' AND g.deleted_at='' AND l.id IN("+placeholders+")", args...)
	if err != nil {
		return nil, err
	}
	shared, err := scanLinks(sharedRows)
	if err != nil {
		return nil, err
	}
	result := make([]Link, 0, len(own)+len(shared))
	seen := map[int64]bool{}
	for _, link := range own {
		if seen[link.ID] {
			continue
		}
		seen[link.ID] = true
		result = append(result, link)
	}
	for _, link := range shared {
		if seen[link.ID] {
			continue
		}
		seen[link.ID] = true
		link.Shared = true
		result = append(result, link)
	}
	favorites, err := favoriteSet(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	applyFavorites(result, favorites)
	return result, nil
}

// ProbeLinks 同步测试指定卡片（自有或共享可见）的连接，返回最新状态与延迟。
func ProbeLinks(ctx context.Context, s *Store, userID int64, ids []int64) ([]Link, error) {
	unique := make([]int64, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return []Link{}, nil
	}
	links, err := s.accessibleLinksByIDs(ctx, userID, unique)
	if err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return nil, ErrNotFound
	}
	order := map[int64]int{}
	for i, id := range unique {
		order[id] = i
	}
	client := newCheckClient()
	jobs := make(chan int)
	var wg sync.WaitGroup
	workers := 6
	if workers > len(links) {
		workers = len(links)
	}
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				link := &links[index]
				state, latency := probeURL(ctx, client, link.URL)
				checkedAt, _ := s.UpdateCheckState(ctx, link.ID, state, latency)
				link.CheckState = state
				link.LatencyMs = latency
				link.CheckedAt = checkedAt
			}
		}()
	}
	for i := range links {
		select {
		case jobs <- i:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return nil, ctx.Err()
		}
	}
	close(jobs)
	wg.Wait()
	sort.SliceStable(links, func(i, j int) bool {
		return order[links[i].ID] < order[links[j].ID]
	})
	return links, nil
}
