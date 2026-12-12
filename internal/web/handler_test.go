package web

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFaviconAndDocumentMetadata(t *testing.T) {
	handler := Handler()
	request := httptest.NewRequest("GET", "/favicon.svg", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 || response.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("favicon 响应错误：%d %s", response.Code, response.Header().Get("Content-Type"))
	}
	body, err := io.ReadAll(response.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "<svg") {
		t.Fatal("favicon 不是 SVG")
	}

	request = httptest.NewRequest("GET", "/", nil)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	body, err = io.ReadAll(response.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	html := string(body)
	if !strings.Contains(html, `rel="icon"`) || !strings.Contains(html, "Navi - 离线优先的团队导航") {
		t.Fatal("HTML 缺少默认 favicon 或标题")
	}
}
