package store

import (
	"context"
	"net/http"
	"sync"
	"time"
)

func CheckLinks(ctx context.Context, s *Store, userID int64, progress func(Link)) (int, int, error) {
	links, err := s.LinksToCheck(ctx, userID)
	if err != nil {
		return 0, 0, err
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	jobs := make(chan Link)
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := 0
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for link := range jobs {
				state := "ok"
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.URL, nil)
				if err == nil {
					var resp *http.Response
					resp, err = client.Do(req)
					if err == nil {
						resp.Body.Close()
						if resp.StatusCode == 404 || resp.StatusCode == 410 {
							state = "not_found"
						}
					} else {
						state = "unreachable"
					}
				} else {
					state = "unreachable"
				}
				_ = s.UpdateCheckState(context.Background(), link.ID, state)
				link.CheckState = state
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
