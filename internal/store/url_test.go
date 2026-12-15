package store

import "testing"

func TestNormalizeURL(t *testing.T) {
	tests := []struct{ input, url, origin, domain string }{{"docs.github.com/zh/actions", "https://docs.github.com/zh/actions", "https://docs.github.com", "github.com"}, {"http://192.168.1.10:8080/gitlab", "http://192.168.1.10:8080/gitlab", "http://192.168.1.10:8080", "192.168.1.10"}, {" localhost:3000/a?x=1#y ", "https://localhost:3000/a?x=1#y", "https://localhost:3000", "localhost"}}
	for _, test := range tests {
		url, origin, _, domain, err := NormalizeURL(test.input)
		if err != nil {
			t.Errorf("%s: %v", test.input, err)
			continue
		}
		if url != test.url || origin != test.origin || domain != test.domain {
			t.Errorf("%s: got %s %s %s", test.input, url, origin, domain)
		}
	}
}
func TestRejectUnsafeURL(t *testing.T) {
	for _, input := range []string{"javascript:alert(1)", "file:///etc/passwd", "ftp://example.com/a", "https://"} {
		if _, _, _, _, err := NormalizeURL(input); err == nil {
			t.Errorf("应拒绝 %s", input)
		}
	}
}

// TestNormalizeURLCaseInsensitive 大写协议与主机名都应被规范化。
func TestNormalizeURLCaseInsensitive(t *testing.T) {
	url, origin, host, domain, err := NormalizeURL("HTTPS://Example.COM/Path")
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://example.com/Path" || origin != "https://example.com" || host != "example.com" || domain != "example.com" {
		t.Fatalf("规范化结果错误：%s %s %s %s", url, origin, host, domain)
	}
}
func TestAlternateURL(t *testing.T) {
	info, err := ParseLinkURLs("example.com", "example.org/backup")
	if err != nil {
		t.Fatal(err)
	}
	if info.AltURL != "https://example.org/backup" {
		t.Fatalf("备用网址未规范化：%s", info.AltURL)
	}
}
