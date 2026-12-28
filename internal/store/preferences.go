package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// 偏好是唯一的自由格式字段集合，这里用显式 schema 兜底，
// 避免错误类型（数组当字符串、null、未知键）写入数据库后让前端渲染崩溃。
const (
	// 圆角范围与前端滑块、radius.ts 保持一致，避免出现只改一半的来源。
	MinRadius = 8
	MaxRadius = 24
)

var allowedCardViews = map[string]bool{"detail": true, "compact": true, "list": true}

var allowedAccents = map[string]bool{
	"blue": true, "violet": true, "green": true, "orange": true, "rose": true,
	"red": true, "pink": true, "lime": true, "teal": true, "cyan": true, "indigo": true, "magenta": true,
}

var allowedFileExtensions = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".svg": true}

// NormalizePreferences 校验并规范化偏好：缺失字段使用默认值，未知字段和错误类型直接拒绝。
func NormalizePreferences(input map[string]any) (Preferences, error) {
	result := DefaultPreferences()
	for key, value := range input {
		switch key {
		case "card_view":
			text, ok := value.(string)
			if !ok || !allowedCardViews[text] {
				return nil, fmt.Errorf("卡片显示方式无效")
			}
			result[key] = text
		case "accent":
			text, ok := value.(string)
			if !ok || !allowedAccents[text] {
				return nil, fmt.Errorf("强调色无效")
			}
			result[key] = text
		case "collapsed_groups", "hidden_shared_groups":
			list, err := normalizeIDList(value)
			if err != nil {
				return nil, fmt.Errorf("%s 无效", key)
			}
			result[key] = list
		case "background":
			text, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("背景图无效")
			}
			if text != "" && !validFileKey(text) {
				return nil, fmt.Errorf("背景图无效")
			}
			result[key] = text
		case "show_frequent", "dismiss_default_password", "confirm_delete":
			flag, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("%s 无效", key)
			}
			result[key] = flag
		case "radius":
			number, ok := normalizeNumber(value)
			if !ok || number < MinRadius || number > MaxRadius {
				return nil, fmt.Errorf("圆角必须在 %d 到 %d 之间", MinRadius, MaxRadius)
			}
			result[key] = int(number)
		default:
			return nil, fmt.Errorf("未知偏好项：%s", key)
		}
	}
	return result, nil
}

// ParsePreferences 读取数据库中的偏好，并逐项修正历史上写入的非法值。
func ParsePreferences(raw string) Preferences {
	result := DefaultPreferences()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return result
	}
	if normalized, err := NormalizePreferences(decoded); err == nil {
		return normalized
	}
	for key, value := range decoded {
		single, err := NormalizePreferences(map[string]any{key: value})
		if err == nil {
			result[key] = single[key]
		}
	}
	return result
}

func normalizeIDList(value any) ([]int64, error) {
	switch list := value.(type) {
	case []int64:
		return append([]int64{}, list...), nil
	case []int:
		result := make([]int64, 0, len(list))
		for _, item := range list {
			result = append(result, int64(item))
		}
		return result, nil
	case []float64:
		result := make([]int64, 0, len(list))
		for _, item := range list {
			if item != float64(int64(item)) {
				return nil, fmt.Errorf("分组编号无效")
			}
			result = append(result, int64(item))
		}
		return result, nil
	case []any:
		result := make([]int64, 0, len(list))
		for _, item := range list {
			number, ok := normalizeNumber(item)
			if !ok || number != float64(int64(number)) {
				return nil, fmt.Errorf("分组编号无效")
			}
			result = append(result, int64(number))
		}
		return result, nil
	default:
		return nil, fmt.Errorf("分组编号无效")
	}
}

func normalizeNumber(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

// validFileKey 只接受数据目录 files/ 下的普通图片文件名，禁止路径穿越。
func validFileKey(key string) bool {
	if key == "" || key != filepath.Base(key) || strings.ContainsAny(key, "/\\") {
		return false
	}
	return allowedFileExtensions[strings.ToLower(filepath.Ext(key))]
}

// preferenceString 读取字符串型偏好，缺失或类型不符时回退默认值。
func preferenceString(prefs Preferences, key, fallback string) string {
	if value, ok := prefs[key].(string); ok && value != "" {
		return value
	}
	return fallback
}

// preferenceInt 读取整型偏好，缺失或类型不符时回退默认值。
func preferenceInt(prefs Preferences, key string, fallback int) int {
	if number, ok := normalizeNumber(prefs[key]); ok {
		return int(number)
	}
	return fallback
}
