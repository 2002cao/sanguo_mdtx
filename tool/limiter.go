package tool

import (
	"context"
	"sync/atomic"
	"time"
)

// Limiter 是压测框架的「限流器」，同时管三件事：
//
//  1. 全局速率（令牌桶）——控制每秒发起多少次完整用例；
//  2. 并发上限（信号量）——控制在途连接数；
//  3. 单连接节奏（可选）——同一连接内两次发包的最小间隔。
//
// 三者可以任意组合：qps<=0 关闭速率限制，concurrency<=0 关闭并发限制。
type Limiter struct {
	bucket *TokenBucket
	sem    chan struct{}
	pace   *TokenBucket

	inflight atomic.Int64
	peak     atomic.Int64
}

// NewLimiter 创建限流器。pacePerSec>0 时启用单连接节奏限制。
func NewLimiter(qps, concurrency int, pacePerSec float64) *Limiter {
	l := &Limiter{}
	if qps > 0 {
		// 桶容量取 1/10 秒的量：既能容纳启动瞬间的抖动，又不会让实测 TPS 明显高于设定值。
		burst := qps / 10
		if burst < 1 {
			burst = 1
		}
		l.bucket = NewTokenBucket(float64(qps), burst)
	}
	if concurrency > 0 {
		l.sem = make(chan struct{}, concurrency)
	}
	if pacePerSec > 0 {
		l.pace = NewTokenBucket(pacePerSec, 1)
	}
	return l
}

// Acquire 获取一个执行槽位（速率先行，再占并发）。返回的 release 必须调用。
func (l *Limiter) Acquire(ctx context.Context) (release func(), err error) {
	if l.bucket != nil {
		if err := l.bucket.Wait(ctx); err != nil {
			return nil, err
		}
	}
	if l.sem != nil {
		select {
		case l.sem <- struct{}{}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	n := l.inflight.Add(1)
	for {
		p := l.peak.Load()
		if n <= p || l.peak.CompareAndSwap(p, n) {
			break
		}
	}
	var once bool
	return func() {
		if once {
			return
		}
		once = true
		l.inflight.Add(-1)
		if l.sem != nil {
			<-l.sem
		}
	}, nil
}

// Pace 用于单连接内的发包节流；未配置时直接返回。
func (l *Limiter) Pace(ctx context.Context) error {
	if l.pace == nil {
		return nil
	}
	return l.pace.Wait(ctx)
}

// Inflight 返回当前在途数量。
func (l *Limiter) Inflight() int64 { return l.inflight.Load() }

// Peak 返回并发峰值。
func (l *Limiter) Peak() int64 { return l.peak.Load() }

// Sleep 是带 ctx 的 sleep 辅助，返回 false 表示被取消。
func Sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
