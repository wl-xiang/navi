package favicon

import (
	"strings"
	"testing"
)

func TestSanitizeSVG(t *testing.T) {
	input := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" onload="alert(1)"><script>alert(1)</script><path d="M0 0h24v24z" fill="#000"/><foreignObject><div>bad</div></foreignObject></svg>`
	output, err := SanitizeSVG([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	text := string(output)
	for _, forbidden := range []string{"script", "onload", "foreignObject", "alert"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("清理结果包含 %s：%s", forbidden, text)
		}
	}
	if !strings.Contains(text, "path") {
		t.Fatal("图形元素被误删")
	}
	// 输出必须保留默认命名空间，否则浏览器不会按 SVG 渲染。
	if !strings.Contains(text, `xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("清理结果丢失 xmlns：%s", text)
	}
}
func TestSanitizeSVGAddsMissingXMLNS(t *testing.T) {
	output, err := SanitizeSVG([]byte(`<svg viewBox="0 0 16 16"><rect width="16" height="16"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), `xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("缺少 xmlns 的输入应补齐默认命名空间：%s", output)
	}
}
func TestRejectInvalidSVG(t *testing.T) {
	if _, err := SanitizeSVG([]byte("<html></html>")); err == nil {
		t.Fatal("非 SVG 应被拒绝")
	}
}
