package tool

import (
	"context"
	"testing"
	"time"
)

func TestTokenBucketRate(t *testing.T) {
	b := NewTokenBucket(100, 1) // 100/s，桶容量 1
	start := time.Now()
	for i := 0; i < 5; i++ {
		if err := b.Wait(context.Background()); err != nil {
			t.Fatalf("Wait 失败: %v", err)
		}
	}
	elapsed := time.Since(start)
	// 第一个令牌立即拿到，之后每 10ms 一个 → 至少 40ms
	if elapsed < 35*time.Millisecond {
		t.Fatalf("限速失效，5 个令牌只用了 %v", elapsed)
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("限速过慢: %v", elapsed)
	}
}

func TestTokenBucketTakeEmpty(t *testing.T) {
	b := NewTokenBucket(1, 1)
	if !b.Take() {
		t.Fatal("初始应有 1 个令牌")
	}
	if b.Take() {
		t.Fatal("令牌用尽后不应成功")
	}
}

func TestTokenBucketContextCancel(t *testing.T) {
	b := NewTokenBucket(1, 1)
	b.Take()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := b.Wait(ctx); err == nil {
		t.Fatal("应因 ctx 超时返回错误")
	}
}

func TestLimiterConcurrency(t *testing.T) {
	l := NewLimiter(0, 2, 0) // 不限速，最多 2 并发
	ctx := context.Background()

	r1, err := l.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := l.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		r3, err := l.Acquire(ctx)
		if err == nil {
			r3()
		}
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("第三个槽位不应立即获得")
	case <-time.After(50 * time.Millisecond):
	}

	r1()
	r2()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("释放后应立即获得槽位")
	}
	if l.Peak() < 2 {
		t.Fatalf("并发峰值应为 2，实际 %d", l.Peak())
	}
}
