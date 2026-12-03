// Command mdtx 是压测框架的入口。
//
// 用法示例（本地模拟服自测，最安全）：
//
//	go run ./cmd/mocklogin -addr 127.0.0.1:20060 &
//	go run ./cmd/mdtx -host 127.0.0.1 -port 20060 -uid 258494524 -qps 20 -c 4 -d 30s
//
// 对已授权环境施压时必须显式加 -authorized。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"mouding/gamecase"
	"mouding/global"
	"mouding/logger"
	"mouding/module"
	"mouding/perf"
	"mouding/reporter"
	"mouding/vector"
)

func main() {
	cfg := global.Default()
	var (
		stages  string
		jreport bool
	)
	flag.StringVar(&cfg.Host, "host", cfg.Host, "目标地址（必填）")
	flag.IntVar(&cfg.Port, "port", cfg.Port, "目标端口")
	flag.StringVar(&cfg.Case, "case", cfg.Case, "用例名，见 -list")
	flag.IntVar(&cfg.Concurrency, "c", cfg.Concurrency, "并发连接数")
	flag.IntVar(&cfg.QPS, "qps", cfg.QPS, "全局 QPS 上限（0=不限）")
	flag.DurationVar(&cfg.Duration, "d", cfg.Duration, "压测时长，如 30s / 5m")
	flag.DurationVar(&cfg.Timeout, "timeout", cfg.Timeout, "单步超时")
	flag.DurationVar(&cfg.KeepAlive, "keepalive", cfg.KeepAlive, "登录后保持连接的时长（0=立即关闭）")
	flag.DurationVar(&cfg.PingEvery, "ping", cfg.PingEvery, "心跳间隔")
	flag.StringVar(&cfg.UID, "uid", "", "账号数字 ID（自动加 BL_ 前缀）")
	flag.StringVar(&cfg.Token, "token", "", "登录 token")
	flag.StringVar(&cfg.Ticket, "ticket", "", "登录票据（base64）")
	var ts uint64
	flag.Uint64Var(&ts, "ts", 0, "登录请求里的时间戳（默认 now+5h，重放时用抓包原值）")
	flag.StringVar(&cfg.Version, "ver", cfg.Version, "客户端版本")
	flag.StringVar(&cfg.Language, "lang", cfg.Language, "语言")
	flag.StringVar(&cfg.ReportPath, "report", "", "JSON 报告输出路径")
	flag.StringVar(&cfg.LogFile, "logfile", "", "日志文件路径（默认 logs/mdtx-<时间>.log）")
	flag.StringVar(&cfg.LogLevel, "log", cfg.LogLevel, "日志级别 debug/info/warn/error")
	flag.BoolVar(&cfg.Verbose, "v", false, "调试日志")
	flag.BoolVar(&cfg.Authorized, "authorized", false, "确认已获得对目标施压的授权（非本地目标必填）")
	flag.BoolVar(&cfg.Once, "once", false, "只执行一次用例（单发验证，不循环加压）")
	flag.StringVar(&stages, "stages", "", "多阶段压测，如 4:200:30s,8:400:60s")
	flag.BoolVar(&jreport, "json", false, "把 JSON 报告打印到标准输出")
	list := flag.Bool("list", false, "列出可用用例")
	flag.Parse()

	if *list {
		fmt.Printf("可用用例: %v\n", gamecase.Names())
		return
	}

	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "参数错误: %v\n\n", err)
		flag.Usage()
		os.Exit(2)
	}

	logger.Init(cfg.LogLevel, cfg.Verbose)
	// 日志走 stderr，控制台进度走 stdout，两者互不干扰。
	logger.SetOutput(os.Stderr)

	logPath := cfg.LogFile
	if logPath == "" {
		logPath = filepath.Join("logs", "mdtx-"+time.Now().Format("20060102-150405")+".log")
	}
	if p, err := logger.SetFile(logPath); err == nil {
		fmt.Printf("日志文件: %s\n", p)
		defer logger.CloseFile()
	} else {
		fmt.Fprintf(os.Stderr, "日志文件创建失败: %v\n", err)
	}
	module.SetTrace(cfg.Verbose)

	cs, err := gamecase.Get(cfg.Case)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(2)
	}

	var vec *vector.Vector
	cfg.Stages = stages
	if ts > 0 {
		cfg.Timestamp = uint32(ts)
	}
	if stages != "" {
		list, err := vector.ParseStages(stages)
		if err != nil {
			fmt.Fprintf(os.Stderr, "阶段解析失败: %v\n", err)
			os.Exit(2)
		}
		vec = &vector.Vector{Name: "multi", Stages: list}
	} else {
		vec = vector.FromConfig(cfg)
	}

	st := perf.New()
	st.Start()

	rep := reporter.Multi{reporter.NewConsole(os.Stdout, !cfg.JSONOnly)}
	if cfg.ReportPath != "" {
		rep = append(rep, reporter.NewJSON(cfg.ReportPath))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Printf("mouding-stress %s (%s)  用例=%s  目标=%s\n", global.Version, global.Commit, cfg.Case, cfg.Addr())
	if !cfg.IsLoopback() {
		fmt.Printf("提醒：正在对远程目标施压，请确认已获得书面授权。\n")
	}

	rep.Start(ctx, cfg, st)

	start := time.Now()
	if cfg.Once {
		st.AddAttempt()
		res, runErr := cs.Run(ctx, cfg, st)
		if runErr != nil {
			st.AddFailure(gamecase.Classify(runErr))
			fmt.Fprintf(os.Stderr, "单次执行失败: %v\n", runErr)
			err = runErr
		} else {
			st.AddSuccess(res.Latency)
			fmt.Printf("\n单次执行成功: %s  用时 %s\n", res.Info, res.Latency.Round(time.Microsecond))
		}
	} else {
		runner := vector.NewRunner(vec, cfg, cs, st)
		err = runner.Run(ctx)
	}
	elapsed := time.Since(start)
	snap := st.Snapshot()
	snap.ElapsedMS = elapsed.Milliseconds()

	_ = rep.Finish(snap)
	if jreport {
		_ = printJSON(snap)
	}

	if err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "压测异常结束: %v\n", err)
		os.Exit(1)
	}
}

func printJSON(s perf.Snapshot) error {
	fmt.Printf("\n{\"success\":%d,\"fail\":%d,\"tps\":%.3f,\"p99_ms\":%.3f}\n",
		s.Success, s.Fail, s.TPS, s.Latency.P99)
	return nil
}

// 保证 sort 被引用（阶段信息排序输出时使用）。
var _ = sort.Strings
