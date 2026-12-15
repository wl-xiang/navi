package config

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Remote        bool
	Port          int
	DataDir       string
	SessionHours  int
	IconFetch     bool
	AdminPassword string
	LogLevel      string
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// defaultDataDir 返回可执行文件同级的 data 目录，避免数据目录随启动时的工作目录漂移。
// go run 的临时可执行文件位于系统临时目录，此时退回工作目录，防止数据写进临时目录。
func defaultDataDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "data"
	}
	dir := filepath.Dir(exe)
	if withinDir(dir, os.TempDir()) {
		return "data"
	}
	return filepath.Join(dir, "data")
}

func withinDir(path, parent string) bool {
	rel, err := filepath.Rel(parent, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func Parse(args []string, output io.Writer) (Config, error) {
	cfg := Config{Port: 8080, DataDir: defaultDataDir(), SessionHours: 168, IconFetch: true, AdminPassword: "admin1234", LogLevel: "info"}
	cfg.DataDir = env("NAVI_DATA_DIR", cfg.DataDir)
	cfg.AdminPassword = env("NAVI_ADMIN_PASSWORD", cfg.AdminPassword)
	cfg.LogLevel = env("NAVI_LOG_LEVEL", cfg.LogLevel)
	if value := env("NAVI_REMOTE", ""); value != "" {
		cfg.Remote = value == "1" || strings.EqualFold(value, "true")
	}
	if value := env("NAVI_ICON_FETCH", ""); value != "" {
		cfg.IconFetch = value != "0" && !strings.EqualFold(value, "false")
	}
	for target, key := range map[*int]string{&cfg.Port: "NAVI_PORT", &cfg.SessionHours: "NAVI_SESSION_HOURS"} {
		if value := env(key, ""); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil {
				return cfg, fmt.Errorf("%s 必须是整数", key)
			}
			*target = parsed
		}
	}
	fs := flag.NewFlagSet("navi", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.BoolVar(&cfg.Remote, "remote", cfg.Remote, "监听所有网卡")
	fs.IntVar(&cfg.Port, "port", cfg.Port, "监听端口")
	fs.StringVar(&cfg.DataDir, "data-dir", cfg.DataDir, "数据目录")
	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return cfg, fmt.Errorf("端口必须在 1 到 65535 之间")
	}
	if cfg.SessionHours < 1 {
		return cfg, fmt.Errorf("会话时长必须大于 0")
	}
	if len(cfg.AdminPassword) < 8 {
		return cfg, fmt.Errorf("默认管理员密码至少 8 位")
	}
	switch strings.ToLower(strings.TrimSpace(cfg.LogLevel)) {
	case "debug", "info", "warn", "error":
		cfg.LogLevel = strings.ToLower(strings.TrimSpace(cfg.LogLevel))
	default:
		return cfg, fmt.Errorf("日志级别必须是 debug、info、warn 或 error")
	}
	return cfg, nil
}

func (c Config) Address() string {
	host := "127.0.0.1"
	if c.Remote {
		host = "0.0.0.0"
	}
	return fmt.Sprintf("%s:%d", host, c.Port)
}
