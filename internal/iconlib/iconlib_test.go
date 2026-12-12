package iconlib

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestLibraryContainsAtLeastFiftyDistinctIcons(t *testing.T) {
	items := Manifest()
	if len(items) < 50 {
		t.Fatalf("内置图标数量=%d", len(items))
	}
	seen := map[string]bool{}
	for _, item := range items {
		if seen[item.ID] {
			t.Fatalf("重复图标：%s", item.ID)
		}
		seen[item.ID] = true
		svg, err := SVG(item.ID)
		if err != nil {
			t.Fatalf("读取 %s：%v", item.ID, err)
		}
		if !strings.Contains(string(svg), "<svg") || !strings.Contains(string(svg), "</svg>") {
			t.Errorf("%s 不是完整 SVG", item.ID)
		}
		var document any
		if err = xml.Unmarshal([]byte(svg), &document); err != nil {
			t.Errorf("%s XML 无效：%v", item.ID, err)
		}
	}
	if len(seen) != len(items) {
		t.Fatal("图标 ID 未去重")
	}
}
