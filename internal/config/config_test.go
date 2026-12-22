package config

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultDataDirSitsNextToExecutable(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skipf("无法获取可执行文件路径: %v", err)
	}
	want := filepath.Join(filepath.Dir(exe), "data")
	if withinDir(filepath.Dir(exe), os.TempDir()) {
		// go test 的二进制位于临时目录，此时应退回工作目录，避免写入临时目录
		want = "data"
	}
	if got := defaultDataDir(); got != want {
		t.Fatalf("defaultDataDir() = %q，期望 %q", got, want)
	}
}

func TestParseKeepsExplicitDataDir(t *testing.T) {
	t.Setenv("NAVI_DATA_DIR", "")
	custom := filepath.Join(t.TempDir(), "custom")
	cfg, err := Parse([]string{"--data-dir", custom}, io.Discard)
	if err != nil {
		t.Fatalf("Parse 失败: %v", err)
	}
	if cfg.DataDir != custom {
		t.Fatalf("DataDir = %q，期望 %q", cfg.DataDir, custom)
	}
}

func TestParseUsesEnvDataDir(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "from-env")
	t.Setenv("NAVI_DATA_DIR", custom)
	cfg, err := Parse(nil, io.Discard)
	if err != nil {
		t.Fatalf("Parse 失败: %v", err)
	}
	if cfg.DataDir != custom {
		t.Fatalf("DataDir = %q，期望 %q", cfg.DataDir, custom)
	}
}

// TestParseHasNoBuiltinAdminPassword 不再内置固定管理员密码：留空表示首次启动随机生成。
func TestParseHasNoBuiltinAdminPassword(t *testing.T) {
	t.Setenv("NAVI_ADMIN_PASSWORD", "")
	cfg, err := Parse(nil, io.Discard)
	if err != nil {
		t.Fatalf("Parse 失败: %v", err)
	}
	if cfg.AdminPassword != "" {
		t.Fatalf("默认管理员密码应为空，实际 %q", cfg.AdminPassword)
	}
	t.Setenv("NAVI_ADMIN_PASSWORD", "short")
	if _, err = Parse(nil, io.Discard); err == nil {
		t.Fatal("显式配置过短的管理员密码应被拒绝")
	}
}
