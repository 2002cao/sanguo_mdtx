// Package gamecase 定义「用例」抽象，并给出登录用例的实现。
//
// 用例是最小压测单元：一次 Run 通常对应一条完整连接的生命周期。
package gamecase

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"mouding/global"
	"mouding/perf"
)

// Result 是用例执行结果。
type Result struct {
	Latency time.Duration
	Info    string // 例如登录响应里的昵称
}

// Case 是一个可压测的场景。
type Case interface {
	// Name 返回用例名（命令行 -case 使用）。
	Name() string
	// Run 执行一次完整用例。
	Run(ctx context.Context, cfg *global.Config, st *perf.Stats) (Result, error)
}

var registry = map[string]Case{}

// Register 注册用例。
func Register(c Case) { registry[c.Name()] = c }

// Get 按名取用例。
func Get(name string) (Case, error) {
	if c, ok := registry[name]; ok {
		return c, nil
	}
	return nil, fmt.Errorf("未知用例 %q，可用：%s", name, strings.Join(Names(), ", "))
}

// Names 返回已注册用例名。
func Names() []string {
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func init() { Register(&LoginCase{}) }

// Classify 把错误归类成稳定的短标签，便于统计。
func Classify(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "ctx"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "超时"):
		return "timeout"
	case strings.Contains(msg, "connection refused"):
		return "conn_refused"
	case strings.Contains(msg, "connectex"):
		return "conn_failed"
	case strings.Contains(msg, "EOF"):
		return "eof"
	case strings.Contains(msg, "reset by peer"):
		return "reset"
	}
	if len(msg) > 48 {
		msg = msg[:48]
	}
	return msg
}
