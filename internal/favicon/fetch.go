package favicon

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type Result struct {
	Title       string
	Data        []byte
	ContentType string
}
type Fetcher struct{ Client *http.Client }

func NewFetcher() *Fetcher {
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("重定向超过 5 次")
		}
		if !allowedPort(req.URL) {
			return fmt.Errorf("端口不受支持")
		}
		return nil
	}}
	return &Fetcher{Client: client}
}
func allowedPort(u *url.URL) bool {
	port := u.Port()
	return port == "" || port == "80" || port == "443"
}
func (f *Fetcher) Fetch(ctx context.Context, raw string) (Result, error) {
	var result Result
	u, err := url.Parse(raw)
	if err != nil || !allowedPort(u) {
		return result, fmt.Errorf("网址或端口不受支持")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return result, err
	}
	req.Header.Set("User-Agent", "navi/1.0")
	resp, err := f.Client.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return result, err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err == nil {
		var walk func(*html.Node)
		var iconRef string
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				switch strings.ToLower(n.Data) {
				case "title":
					if n.FirstChild != nil {
						result.Title = strings.TrimSpace(n.FirstChild.Data)
					}
				case "meta":
					var property, content string
					for _, a := range n.Attr {
						if a.Key == "property" || a.Key == "name" {
							property = a.Val
						}
						if a.Key == "content" {
							content = a.Val
						}
					}
					if (property == "og:title" || property == "twitter:title") && content != "" {
						result.Title = content
					}
				case "link":
					var rel, href string
					for _, a := range n.Attr {
						if a.Key == "rel" {
							rel = strings.ToLower(a.Val)
						}
						if a.Key == "href" {
							href = a.Val
						}
					}
					if href != "" && (strings.Contains(rel, "icon")) {
						iconRef = href
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if iconRef != "" {
			if ref, err := url.Parse(iconRef); err == nil {
				result.Data, result.ContentType, _ = f.downloadIcon(ctx, resp.Request.URL.ResolveReference(ref).String())
			}
		}
	}
	if result.Title == "" {
		result.Title = u.Hostname()
	}
	if len(result.Data) == 0 {
		fallback := resp.Request.URL.Scheme + "://" + resp.Request.URL.Host + "/favicon.ico"
		result.Data, result.ContentType, _ = f.downloadIcon(ctx, fallback)
	}
	return result, nil
}
func (f *Fetcher) downloadIcon(ctx context.Context, raw string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := f.Client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("图标响应 %d", resp.StatusCode)
	}
	kind := strings.ToLower(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	allowed := map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "image/x-icon": true, "image/vnd.microsoft.icon": true}
	if !allowed[kind] {
		return nil, "", fmt.Errorf("图标类型不受支持")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > 512*1024 {
		return nil, "", fmt.Errorf("图标超过 512 KB")
	}
	return data, kind, nil
}
func (f *Fetcher) DownloadIcon(ctx context.Context, raw string) ([]byte, string, error) {
	u, err := url.Parse(raw)
	if err != nil || !allowedPort(u) {
		return nil, "", fmt.Errorf("图标网址或端口不受支持")
	}
	if strings.HasSuffix(strings.ToLower(u.Path), ".svg") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, "", err
		}
		resp, err := f.Client.Do(req)
		if err != nil {
			return nil, "", err
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024+1))
		if err != nil || len(data) > 256*1024 {
			return nil, "", fmt.Errorf("SVG 无效或过大")
		}
		return data, "image/svg+xml", nil
	}
	return f.downloadIcon(ctx, raw)
}
