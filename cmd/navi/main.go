package main

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"
	"navi/internal/api"
	"navi/internal/auth"
	"navi/internal/config"
	"navi/internal/store"
)

var version = "dev"
var commit = "unknown"

func main() {
	if err := run(); err != nil {
		slog.Error("navi 退出", "error", err)
		os.Exit(1)
	}
}
func run() error {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "version":
			fmt.Printf("navi %s (%s)\n", version, commit)
			return nil
		case "gzip":
			if len(args) != 2 {
				return fmt.Errorf("用法：navi gzip <文件>")
			}
			return gzipFile(args[1])
		case "frontend":
			if len(args) != 3 {
				return fmt.Errorf("用法：navi frontend <index.html> <输出目录>")
			}
			return prepareFrontend(args[1], args[2])
		case "clean":
			return cleanArtifacts()
		case "user":
			return userCommand(args[1:])
		}
	}
	cfg, err := config.Parse(args, os.Stderr)
	if err != nil {
		return err
	}
	if err = setupLogging(cfg.LogLevel); err != nil {
		return err
	}
	s, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer s.Close()
	initialized, err := s.HasUsers(context.Background())
	if err != nil {
		return err
	}
	generated := false
	if !initialized && cfg.AdminPassword == "" {
		if cfg.AdminPassword, err = auth.RandomPassword(); err != nil {
			return err
		}
		generated = true
	}
	if err = s.EnsureDefaultAdmin(context.Background(), cfg.AdminPassword); err != nil {
		return err
	}
	if generated {
		slog.Warn("首次启动已创建管理员 admin，并生成随机初始密码，请登录后尽快修改", "username", "admin", "password", cfg.AdminPassword)
	}
	handler := api.NewServer(s, cfg)
	// 抓取图标与导入大备份都可能超过 60 秒，写超时交给各处理函数自己控制，避免长请求被服务器提前掐断。
	server := &http.Server{Addr: cfg.Address(), Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 10 * time.Minute, WriteTimeout: 0, IdleTimeout: 120 * time.Second}
	stopCleanup := make(chan struct{})
	defer close(stopCleanup)
	go func() {
		_ = s.CleanupTrash(context.Background())
		_ = s.CleanupSessions(context.Background())
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = s.CleanupTrash(context.Background())
				_ = s.CleanupSessions(context.Background())
			case <-stopCleanup:
				return
			}
		}
	}()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	slog.Info("navi 已启动", "address", "http://"+cfg.Address(), "data", cfg.DataDir)
	if err = server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// setupLogging 让 NAVI_LOG_LEVEL 真正生效，非法级别在启动阶段就会报错。
func setupLogging(level string) error {
	var parsed slog.Level
	if err := parsed.UnmarshalText([]byte(strings.ToLower(level))); err != nil {
		return fmt.Errorf("日志级别无效：%s", level)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: parsed})))
	return nil
}

func gzipFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file, err := os.Create(path + ".gz")
	if err != nil {
		return err
	}
	writer, _ := gzip.NewWriterLevel(file, gzip.BestCompression)
	_, writeErr := writer.Write(data)
	closeErr := writer.Close()
	fileErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return fileErr
}
func prepareFrontend(source, dist string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dist, 0o750); err != nil {
		return err
	}
	if err = os.MkdirAll("bin", 0o750); err != nil {
		return err
	}
	target := filepath.Join(dist, "index.html")
	if err = os.WriteFile(target, data, 0o600); err != nil {
		return err
	}
	return gzipFile(target)
}
func cleanArtifacts() error {
	if err := cleanBin(); err != nil {
		return err
	}
	for _, path := range []string{filepath.Join("web", "dist"), filepath.Join("web", "node_modules", ".vite")} {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	for _, path := range []string{filepath.Join("internal", "web", "dist", "index.html"), filepath.Join("internal", "web", "dist", "index.html.gz")} {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// cleanBin 只清理构建产物；数据目录默认位于可执行文件同级，可能落在 bin 下，必须保留。
func cleanBin() error {
	entries, err := os.ReadDir("bin")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		path := filepath.Join("bin", entry.Name())
		if entry.IsDir() && isDataDir(path) {
			continue
		}
		if err = os.RemoveAll(path); err != nil {
			return err
		}
	}
	return nil
}

func isDataDir(path string) bool {
	for _, name := range []string{"navi.db", "navi.db-wal", "navi.db-shm"} {
		if _, err := os.Stat(filepath.Join(path, name)); err == nil {
			return true
		}
	}
	return false
}
func userCommand(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("用法：navi user add <用户名> [--data-dir 目录] 或 navi user passwd <用户名>")
	}
	action, username := args[0], args[1]
	cfg, err := config.Parse(args[2:], os.Stderr)
	if err != nil {
		return err
	}
	s, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer s.Close()
	if action != "add" && action != "passwd" {
		return fmt.Errorf("未知用户命令 %s", action)
	}
	fmt.Print("请输入至少 8 位密码：")
	raw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		fmt.Print("读取失败，请直接输入密码：")
		raw, _, err = bufioReadLine(os.Stdin)
		if err != nil {
			return err
		}
	}
	password := string(raw)
	if action == "add" {
		u, err := s.CreateUser(context.Background(), username, "", password)
		if err != nil {
			return err
		}
		fmt.Printf("已创建用户 %s（ID %d）\n", u.Username, u.ID)
		return nil
	}
	u, err := s.UserByName(context.Background(), username)
	if err != nil {
		return err
	}
	if err = s.SetPassword(context.Background(), u.ID, password); err != nil {
		return err
	}
	fmt.Println("密码已重置")
	return nil
}
func bufioReadLine(reader io.Reader) ([]byte, bool, error) {
	var data []byte
	buffer := make([]byte, 1)
	for {
		n, err := reader.Read(buffer)
		if n > 0 {
			if buffer[0] == '\n' {
				break
			}
			if buffer[0] != '\r' {
				data = append(data, buffer[0])
			}
		}
		if err != nil {
			if err == io.EOF && len(data) > 0 {
				return data, true, nil
			}
			return nil, false, err
		}
	}
	return data, true, nil
}
