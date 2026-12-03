package vector

import (
	"context"
	"errors"
	"sync"
	"time"

	"mouding/gamecase"
	"mouding/global"
	"mouding/logger"
	"mouding/perf"
	"mouding/tool"
)

// Runner 按向量顺序执行各阶段。
type Runner struct {
	vec *Vector
	cfg *global.Config
	cs  gamecase.Case
	st  *perf.Stats
}

// NewRunner 创建执行器。
func NewRunner(vec *Vector, cfg *global.Config, cs gamecase.Case, st *perf.Stats) *Runner {
	return &Runner{vec: vec, cfg: cfg, cs: cs, st: st}
}

// Vector 返回当前向量。
func (r *Runner) Vector() *Vector { return r.vec }

// Run 执行整个向量；ctx 取消时提前返回。
func (r *Runner) Run(ctx context.Context) error {
	for i, stg := range r.vec.Stages {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		logger.Info("阶段开始", "index", i+1, "total", len(r.vec.Stages), "stage", stg.String())
		if err := r.runStage(ctx, stg); err != nil {
			return err
		}
		logger.Info("阶段结束", "index", i+1, "stage", stg.Name)
	}
	return nil
}

func (r *Runner) runStage(ctx context.Context, stg Stage) error {
	sctx, cancel := context.WithTimeout(ctx, stg.Duration)
	defer cancel()

	lim := tool.NewLimiter(stg.QPS, stg.Concurrency, 0)

	var wg sync.WaitGroup
	for i := 0; i < stg.Concurrency; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if stg.RampUp > 0 {
				delay := time.Duration(int64(stg.RampUp) * int64(idx) / int64(stg.Concurrency))
				if !tool.Sleep(sctx, delay) {
					return
				}
			}
			r.worker(sctx, lim)
		}(i)
	}
	wg.Wait()

	if err := ctx.Err(); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// worker 是一个并发槽位：循环「限流 → 执行用例 → 记录指标」。
func (r *Runner) worker(ctx context.Context, lim *tool.Limiter) {
	for {
		if ctx.Err() != nil {
			return
		}
		release, err := lim.Acquire(ctx)
		if err != nil {
			return
		}

		res, err := r.cs.Run(ctx, r.cfg, r.st)
		release()

		if err != nil {
			kind := gamecase.Classify(err)
			// 阶段到期导致的取消不算失败，也不计入尝试次数
			if ctx.Err() != nil || kind == "ctx" {
				return
			}
			r.st.AddAttempt()
			r.st.AddFailure(kind)
			logger.Debug("用例失败", "err", err, "kind", kind)
			continue
		}
		r.st.AddAttempt()
		r.st.AddSuccess(res.Latency)
	}
}
