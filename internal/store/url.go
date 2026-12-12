package store

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/publicsuffix"
)

type URLInfo struct {
	URL    string
	AltURL string
	Origin string
	Host   string
	Domain string
}

func NormalizeURL(raw string) (string, string, string, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", "", "", fmt.Errorf("网址不能为空")
	}
	if len(raw) > 4096 {
		return "", "", "", "", fmt.Errorf("网址不能超过 4096 个字符")
	}
	if !strings.Contains(raw, "://") {
		first := raw
		if index := strings.Index(first, "/"); index >= 0 {
			first = first[:index]
		}
		if colon := strings.LastIndex(first, ":"); colon >= 0 {
			if _, err := strconv.Atoi(first[colon+1:]); err != nil {
				return "", "", "", "", fmt.Errorf("只允许 http 和 https 网址")
			}
		}
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", "", "", fmt.Errorf("网址格式无效")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", "", "", "", fmt.Errorf("只允许 http 和 https 网址")
	}
	if u.Hostname() == "" || u.User != nil {
		return "", "", "", "", fmt.Errorf("网址必须包含有效主机名")
	}
	if strings.ContainsAny(u.Host, " \t\r\n") {
		return "", "", "", "", fmt.Errorf("主机名无效")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	u.Host = host
	if port != "" {
		u.Host = net.JoinHostPort(host, port)
	}
	normalized := u.String()
	origin := u.Scheme + "://" + u.Host
	domain := host
	if net.ParseIP(host) == nil {
		if value, e := publicsuffix.EffectiveTLDPlusOne(host); e == nil {
			domain = value
		}
	}
	return normalized, origin, host, domain, nil
}

func effectivePort(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "http" {
		return "80"
	}
	if u.Scheme == "https" {
		return "443"
	}
	return ""
}

func ParseLinkURLs(raw, alt string) (URLInfo, error) {
	normalized, origin, host, domain, err := NormalizeURL(raw)
	if err != nil {
		return URLInfo{}, err
	}
	info := URLInfo{URL: normalized, Origin: origin, Host: host, Domain: domain}
	if strings.TrimSpace(alt) != "" {
		info.AltURL, _, _, _, err = NormalizeURL(alt)
		if err != nil {
			return URLInfo{}, fmt.Errorf("备用网址：%w", err)
		}
	}
	return info, nil
}
