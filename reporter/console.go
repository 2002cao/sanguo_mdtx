package reporter

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"mouding/global"
	"mouding/perf"
)

// Console 输出实时进度行 + 最终汇总表。
type Console struct {
	out  io.Writer
	live bool

	mu      sync.Mutex
	stop    chan struct{}
	done    chan struct{}
	started bool
	stopped bool
}

// NewConsole 创建控制台输出。live=true 时每秒刷新一行进度。
func NewConsole(out io.Writer, live bool) *Console {
	if out == nil {
		out = os.Stdout
	}
	return &Console{out: out, live: live, stop: make(chan struct{}), done: make(chan struct{})}
}

// Name 实现 Reporter。
func (c *Console) Name() string { return "console" }

// Start 启动实时进度刷新。
func (c *Console) Start(ctx context.Context, cfg *global.Config, st *perf.Stats) {
	c.mu.Lock()
	c.started = true
	c.mu.Unlock()
	if !c.live {
		return
	}

	fmt.Fprintf(c.out, "目标 %s  用例 %s  版本 %s (%s)\n", cfg.Addr(), cfg.Case, global.Version, global.Commit)
	fmt.Fprintf(c.out, "仅可用于已授权的压测环境；按 Ctrl+C 提前结束并输出报告。\n\n")

	go func() {
		defer close(c.done)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-c.stop:
				fmt.Fprintln(c.out)
				return
			case <-ctx.Done():
				fmt.Fprintln(c.out)
				return
			case <-t.C:
				s := st.Snapshot()
				c.printLive(s)
			}
		}
	}()
}

func (c *Console) printLive(s perf.Snapshot) {
	line := fmt.Sprintf("%6.1fs  TPS %7.2f  ok %6d  fail %5d  p50 %8s  p99 %9s  流量 %s/%s",
		float64(s.ElapsedMS)/1000.0, s.TPS, s.Success, s.Fail,
		FormatMS(s.Latency.P50), FormatMS(s.Latency.P99),
		FormatBytes(s.BytesOut), FormatBytes(s.BytesIn))
	// 行内覆盖，避免刷屏
	fmt.Fprintf(c.out, "\r%-110s", line)
}

// Finish 输出汇总。
func (c *Console) Finish(s perf.Snapshot) error {
	c.mu.Lock()
	started, live := c.started, c.live
	if started && live && !c.stopped {
		c.stopped = true
		close(c.stop)
	}
	c.mu.Unlock()

	if started && live {
		<-c.done
	}

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(strings.Repeat("─", 72) + "\n")
	b.WriteString("压测结果汇总\n")
	b.WriteString(strings.Repeat("─", 72) + "\n")

	row := func(k, v string) { b.WriteString(fmt.Sprintf("  %-22s %s\n", k, v)) }

	row("运行时长", (time.Duration(s.ElapsedMS) * time.Millisecond).String())
	row("尝试 / 成功 / 失败", fmt.Sprintf("%d / %d / %d", s.Attempts, s.Success, s.Fail))
	row("成功率", fmt.Sprintf("%.2f%%", s.SuccessRate))
	row("吞吐 TPS", fmt.Sprintf("%.2f", s.TPS))
	row("超时", fmt.Sprintf("%d", s.Timeout))
	b.WriteString("\n")
	row("连接成功 / 失败", fmt.Sprintf("%d / %d", s.ConnOK, s.ConnFail))
	row("握手成功 / 失败", fmt.Sprintf("%d / %d", s.HandOK, s.HandFail))
	row("登录成功 / 失败", fmt.Sprintf("%d / %d", s.LoginOK, s.LoginFail))
	b.WriteString("\n")
	row("用例延迟 avg/p50/p90/p99", fmt.Sprintf("%s / %s / %s / %s",
		FormatMS(s.Latency.AvgMS), FormatMS(s.Latency.P50), FormatMS(s.Latency.P90), FormatMS(s.Latency.P99)))
	row("握手延迟 avg/p99", fmt.Sprintf("%s / %s", FormatMS(s.Handshake.AvgMS), FormatMS(s.Handshake.P99)))
	row("登录延迟 avg/p99", fmt.Sprintf("%s / %s", FormatMS(s.Login.AvgMS), FormatMS(s.Login.P99)))
	b.WriteString("\n")
	row("发送/接收帧", fmt.Sprintf("%d / %d", s.FramesOut, s.FramesIn))
	row("发送/接收字节", fmt.Sprintf("%s / %s", FormatBytes(s.BytesOut), FormatBytes(s.BytesIn)))

	if len(s.Errors) > 0 {
		b.WriteString("\n  错误分布:\n")
		type kv struct {
			k string
			v int64
		}
		var list []kv
		for k, v := range s.Errors {
			list = append(list, kv{k, v})
		}
		for i := 0; i < len(list); i++ {
			for j := i + 1; j < len(list); j++ {
				if list[j].v > list[i].v {
					list[i], list[j] = list[j], list[i]
				}
			}
		}
		for _, e := range list {
			b.WriteString(fmt.Sprintf("    %-40s %d\n", e.k, e.v))
		}
	}
	b.WriteString(strings.Repeat("─", 72) + "\n")
	fmt.Fprint(c.out, b.String())
	return nil
}
