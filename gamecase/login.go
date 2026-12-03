package gamecase

import (
	"context"
	"fmt"
	"time"

	"mouding/global"
	"mouding/logger"
	"mouding/module"
	"mouding/perf"
)

// LoginCase 是「建立连接 → 握手 → 登录 → 保活」的完整场景。
//
// 它是压测的主用例：一条连接只跑一次，跑完即关闭。
type LoginCase struct{}

// Name 实现 Case。
func (l *LoginCase) Name() string { return "login" }

// Run 实现 Case。
func (l *LoginCase) Run(ctx context.Context, cfg *global.Config, st *perf.Stats) (Result, error) {
	start := time.Now()
	cli := module.NewClient(cfg, st)
	defer func() { _ = cli.Close() }()

	if err := cli.Connect(ctx); err != nil {
		return Result{}, err
	}
	if err := cli.Handshake(ctx); err != nil {
		return Result{}, err
	}
	res, err := cli.Login(ctx)
	if err != nil {
		return Result{}, err
	}

	if cfg.KeepAlive > 0 {
		cli.KeepAlive(ctx, cfg.KeepAlive, cfg.PingEvery)
	}

	info := fmt.Sprintf("uid=%s nickname=%s", res.UID, res.Nickname)
	logger.Debug("登录用例完成", "info", info, "cost", time.Since(start))
	return Result{Latency: time.Since(start), Info: info}, nil
}
