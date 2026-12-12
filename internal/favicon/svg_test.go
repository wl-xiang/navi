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
}
func TestRejectInvalidSVG(t *testing.T) {
	if _, err := SanitizeSVG([]byte("<html></html>")); err == nil {
		t.Fatal("非 SVG 应被拒绝")
	}
}
