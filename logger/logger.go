// Package logger 提供分级、结构化、并发安全的日志。
//
// 基于标准库 log/slog：底层零依赖，支持文本/JSON 两种输出。
package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	mu       sync.RWMutex
	level              = slog.LevelInfo
	sink     io.Writer = os.Stdout
	fileSink io.Writer
	text     = true
	prefix   = ""
)

// Init 初始化全局日志。lvl 支持 debug/info/warn/error。
func Init(lvl string, verbose bool) {
	mu.Lock()
	defer mu.Unlock()
	level = parseLevel(lvl)
	if verbose {
		level = slog.LevelDebug
	}
	build()
}

// SetOutput 切换输出目标（主要给测试用）。
func SetOutput(w io.Writer) {
	mu.Lock()
	defer mu.Unlock()
	sink = w
	build()
}

// SetJSON 切换为 JSON 输出。
func SetJSON(on bool) {
	mu.Lock()
	defer mu.Unlock()
	text = !on
	build()
}

func build() {
	opts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				if t, ok := a.Value.Any().(time.Time); ok {
					a.Value = slog.StringValue(t.Format("15:04:05.000"))
				}
			}
			return a
		},
	}
	var h slog.Handler
	w := sink
	if fileSink != nil {
		w = io.MultiWriter(sink, fileSink)
	}
	if text {
		h = slog.NewTextHandler(w, opts)
	} else {
		h = slog.NewJSONHandler(w, opts)
	}
	if prefix != "" {
		h = &prefixed{Handler: h, prefix: prefix}
	}
	slog.SetDefault(slog.New(h))
}

// SetFile 同时把日志写入文件（自动建目录），返回最终路径。
func SetFile(path string) (string, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}
	mu.Lock()
	fileSink = f
	build()
	mu.Unlock()
	return path, nil
}

// CloseFile 关闭文件输出。
func CloseFile() {
	mu.Lock()
	defer mu.Unlock()
	if f, ok := fileSink.(*os.File); ok && f != nil {
		_ = f.Close()
	}
	fileSink = nil
	build()
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// With 返回带固定字段的 logger，便于按连接/用例打标。
func With(kv ...any) *slog.Logger { return slog.With(kv...) }

func Debug(msg string, kv ...any) { slog.Debug(msg, kv...) }
func Info(msg string, kv ...any)  { slog.Info(msg, kv...) }
func Warn(msg string, kv ...any)  { slog.Warn(msg, kv...) }
func Error(msg string, kv ...any) { slog.Error(msg, kv...) }

// Logf 风格的兼容接口（少量地方用）。
func Debugf(format string, args ...any) { slog.Debug(sprintf(format, args...)) }
func Infof(format string, args ...any)  { slog.Info(sprintf(format, args...)) }
func Warnf(format string, args ...any)  { slog.Warn(sprintf(format, args...)) }
func Errorf(format string, args ...any) { slog.Error(sprintf(format, args...)) }

func sprintf(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}

type prefixed struct {
	slog.Handler
	prefix string
}

func (p *prefixed) Handle(ctx context.Context, r slog.Record) error {
	r.Message = p.prefix + r.Message
	return p.Handler.Handle(ctx, r)
}

func (p *prefixed) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &prefixed{Handler: p.Handler.WithAttrs(attrs), prefix: p.prefix}
}

func (p *prefixed) WithGroup(name string) slog.Handler {
	return &prefixed{Handler: p.Handler.WithGroup(name), prefix: p.prefix}
}
