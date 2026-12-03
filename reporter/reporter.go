// Package reporter 负责把 perf 快照输出成人能看或机器能读的形式。
package reporter

import (
	"context"
	"time"

	"mouding/global"
	"mouding/perf"
)

// Reporter 是输出后端。
type Reporter interface {
	// Name 返回后端名。
	Name() string
	// Start 在压测开始时调用（可启动实时刷新协程）。
	Start(ctx context.Context, cfg *global.Config, st *perf.Stats)
	// Finish 在压测结束时调用，输出最终结果。
	Finish(s perf.Snapshot) error
}

// Multi 把多个 reporter 组合成一个。
type Multi []Reporter

// Start 实现 Reporter。
func (m Multi) Start(ctx context.Context, cfg *global.Config, st *perf.Stats) {
	for _, r := range m {
		r.Start(ctx, cfg, st)
	}
}

// Finish 实现 Reporter。
func (m Multi) Finish(s perf.Snapshot) error {
	var firstErr error
	for _, r := range m {
		if err := r.Finish(s); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// FormatMS 把毫秒数格式化成便于阅读的字符串。
func FormatMS(ms float64) string {
	if ms <= 0 {
		return "-"
	}
	if ms >= 1000 {
		return time.Duration(ms * float64(time.Millisecond)).Round(time.Millisecond).String()
	}
	return time.Duration(ms * float64(time.Millisecond)).Round(10 * time.Microsecond).String()
}

// FormatBytes 把字节数转成 KB/MB。
func FormatBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * 1024
	)
	switch {
	case n >= mb:
		return itoa(n/mb) + " MB"
	case n >= kb:
		return itoa(n/kb) + " KB"
	default:
		return itoa(n) + " B"
	}
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
