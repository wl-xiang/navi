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

// TestNormalizeURLIPv6AndDefaultPort IPv6 主机保留方括号，默认端口从地址中剔除。
func TestNormalizeURLIPv6AndDefaultPort(t *testing.T) {
	cases := []struct{ input, url, origin, host, domain string }{
		{"http://[2001:db8::1]/path", "http://[2001:db8::1]/path", "http://[2001:db8::1]", "2001:db8::1", "2001:db8::1"},
		{"http://[2001:db8::1]:8080/x", "http://[2001:db8::1]:8080/x", "http://[2001:db8::1]:8080", "2001:db8::1", "2001:db8::1"},
		{"https://example.com:443/a", "https://example.com/a", "https://example.com", "example.com", "example.com"},
		{"http://example.com:80", "http://example.com", "http://example.com", "example.com", "example.com"},
		{"https://example.com:8443/a", "https://example.com:8443/a", "https://example.com:8443", "example.com", "example.com"},
	}
	for _, test := range cases {
		url, origin, host, domain, err := NormalizeURL(test.input)
		if err != nil {
			t.Errorf("%s: %v", test.input, err)
			continue
		}
		if url != test.url || origin != test.origin || host != test.host || domain != test.domain {
			t.Errorf("%s: got url=%s origin=%s host=%s domain=%s", test.input, url, origin, host, domain)
		}
	}
}

// TestNormalizeURLIDN 国际化域名统一转成 punycode。
func TestNormalizeURLIDN(t *testing.T) {
	url, origin, host, domain, err := NormalizeURL("https://例子.测试/路径")
	if err != nil {
		t.Fatal(err)
	}
	if host != "xn--fsqu00a.xn--0zwm56d" || domain != host || origin != "https://"+host || url != "https://"+host+"/%E8%B7%AF%E5%BE%84" {
		t.Fatalf("IDN 规范化错误：url=%s origin=%s host=%s domain=%s", url, origin, host, domain)
	}
}
