// Package global 存放全局配置、协议常量与构建信息。
//
// 分层约定：global 是最底层，不依赖本项目其它包，任何层都可以引用它。
package global

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Config 是压测任务的完整配置，由 cmd 层解析命令行后传入。
type Config struct {
	// 目标
	Host string
	Port int

	// 用例与压力
	Case        string
	Stages      string // -stages 原始串（仅用于报告留档）
	Concurrency int
	Duration    time.Duration
	QPS         int // 全局 QPS 上限，0 表示不限

	// 连接行为
	Timeout   time.Duration // 单步超时（握手/登录/读帧）
	KeepAlive time.Duration // 登录后保持连接的时长，0 表示立即关闭
	PingEvery time.Duration // 心跳间隔

	// 账号
	UID       string
	Token     string
	Timestamp uint32 // 登录请求里的时间戳；0 表示用 now+5h
	Ticket    string
	Version   string
	Language  string

	// 安全与输出
	Once       bool   // 只跑一次用例就退出（单发验证）
	Authorized bool   // 非回环地址必须显式声明已获授权
	Verbose    bool   // 调试日志（同时输出帧级收发）
	LogLevel   string // debug/info/warn/error
	LogFile    string // 日志文件路径，空则自动写到 logs/
	ReportPath string // JSON 报告输出路径，空表示不写
	JSONOnly   bool   // 只输出最终 JSON，不打印实时进度
}

// Default 返回保守的默认值：默认 1 并发、10 秒、1 QPS，避免误伤目标。
func Default() *Config {
	return &Config{
		Port:        20060,
		Case:        "login",
		Concurrency: 1,
		Duration:    10 * time.Second,
		QPS:         1,
		Timeout:     5 * time.Second,
		KeepAlive:   0,
		PingEvery:   3 * time.Second,
		Version:     "1.39.0",
		Language:    "Chinese",
		LogLevel:    "info",
	}
}

// Addr 返回 host:port 形式的地址。
func (c *Config) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// IsLoopback 判断目标是否为本地地址。
func (c *Config) IsLoopback() bool {
	h := strings.TrimSpace(c.Host)
	if h == "" {
		return false
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// Validate 做基本校验，并强制「非本地目标必须显式授权」。
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("必须通过 -host 指定目标地址")
	}
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("端口非法：%d", c.Port)
	}
	if c.Concurrency <= 0 {
		return fmt.Errorf("并发数必须大于 0")
	}
	if c.Duration <= 0 {
		return fmt.Errorf("压测时长必须大于 0")
	}
	if c.QPS < 0 {
		return fmt.Errorf("QPS 不能为负")
	}
	if c.Timeout <= 0 {
		c.Timeout = 5 * time.Second
	}
	if c.PingEvery <= 0 {
		c.PingEvery = 3 * time.Second
	}
	if c.UID == "" {
		return fmt.Errorf("必须通过 -uid 指定账号（形如 258494524，会自动加 BL_ 前缀）")
	}
	if !c.IsLoopback() && !c.Authorized {
		return fmt.Errorf("目标是远程地址 %s，压测前必须显式加 -authorized 声明已获得授权（仅可对自有/授权环境施压）", c.Host)
	}
	return nil
}

// AccountID 返回协议里的账号标识：BL_<uid>。
func (c *Config) AccountID() string {
	if strings.HasPrefix(c.UID, "BL_") {
		return c.UID
	}
	return "BL_" + c.UID
}
