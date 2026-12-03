package tool

import (
	"context"
	"sync"
	"time"
)

// TokenBucket 是标准令牌桶：
//   - capacity 为桶容量（允许的突发量）；
//   - rate 为每秒补充的令牌数；
//   - 取不到令牌时 Wait 会阻塞到下一个令牌可用，或 ctx 取消。
//
// 与 golang.org/x/time/rate 的语义一致，但零依赖、可控。
type TokenBucket struct {
	mu       sync.Mutex
	capacity float64
	rate     float64 // tokens / second
	tokens   float64
	last     time.Time
	now      func() time.Time // 便于测试注入

	taken uint64 // 累计取走的令牌数（指标用）
}

// NewTokenBucket 创建令牌桶。rate<=0 表示不限速（返回一个永远有令牌的桶）。
func NewTokenBucket(rate float64, capacity int) *TokenBucket {
	if capacity <= 0 {
		capacity = 1
	}
	if rate <= 0 {
		capacity = int(^uint(0) >> 1)
	}
	b := &TokenBucket{
		capacity: float64(capacity),
		rate:     rate,
		tokens:   float64(capacity),
		last:     time.Now(),
		now:      time.Now,
	}
	return b
}

// SetNow 注入时间源（单元测试用）。
func (b *TokenBucket) SetNow(fn func() time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.now = fn
	b.last = fn()
}

func (b *TokenBucket) refill() {
	if b.rate <= 0 {
		b.tokens = b.capacity
		b.last = b.now()
		return
	}
	now := b.now()
	elapsed := now.Sub(b.last).Seconds()
	if elapsed <= 0 {
		return
	}
	b.last = now
	b.tokens += elapsed * b.rate
	if b.tokens > b.capacity {
		b.tokens = b.capacity
	}
}

// Take 非阻塞取一个令牌。
func (b *TokenBucket) Take() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	if b.tokens >= 1 {
		b.tokens--
		b.taken++
		return true
	}
	return false
}

// Wait 阻塞直到取得令牌或 ctx 结束。
func (b *TokenBucket) Wait(ctx context.Context) error {
	for {
		b.mu.Lock()
		b.refill()
		if b.tokens >= 1 {
			b.tokens--
			b.taken++
			b.mu.Unlock()
			return nil
		}
		var wait time.Duration
		if b.rate > 0 {
			need := 1 - b.tokens
			wait = time.Duration(need / b.rate * float64(time.Second))
			if wait <= 0 {
				wait = time.Microsecond
			}
		} else {
			wait = time.Millisecond
		}
		b.mu.Unlock()

		if wait > 50*time.Millisecond {
			wait = 50 * time.Millisecond // 分段等待，保证 ctx 及时响应
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// Tokens 返回当前可用令牌数（近似值，仅用于观测）。
func (b *TokenBucket) Tokens() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	return b.tokens
}

// Taken 返回累计取走的令牌数。
func (b *TokenBucket) Taken() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.taken
}
