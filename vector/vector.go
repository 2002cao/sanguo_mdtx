// Package vector 定义「压测向量」并负责调度执行。
//
// 一个向量由若干阶段（Stage）组成，每个阶段独立设置并发、QPS 与时长，
// 便于做阶梯加压：4 并发 30 秒 → 8 并发 60 秒 → …
package vector

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"mouding/global"
)

// Stage 是一个加压阶段。
type Stage struct {
	Name        string
	Concurrency int
	QPS         int // 0 表示不限
	Duration    time.Duration
	RampUp      time.Duration // 并发爬坡时长，0 表示瞬间拉满
}

// String 便于日志输出。
func (s Stage) String() string {
	return fmt.Sprintf("%s{并发=%d QPS=%d 时长=%s 爬坡=%s}",
		s.Name, s.Concurrency, s.QPS, s.Duration, s.RampUp)
}

// Vector 是一组阶段。
type Vector struct {
	Name   string
	Stages []Stage
}

// FromConfig 用命令行配置构造单阶段向量。
func FromConfig(cfg *global.Config) *Vector {
	return &Vector{
		Name: "single",
		Stages: []Stage{{
			Name:        "stage-1",
			Concurrency: cfg.Concurrency,
			QPS:         cfg.QPS,
			Duration:    cfg.Duration,
		}},
	}
}

// ParseStages 解析形如 "4:200:30s,8:400:60s" 的阶段串。
// 格式：并发:QPS:时长[:爬坡]，时长/爬坡使用 Go duration 语法。
func ParseStages(spec string) ([]Stage, error) {
	var out []Stage
	parts := strings.Split(strings.TrimSpace(spec), ",")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		f := strings.Split(p, ":")
		if len(f) < 3 || len(f) > 4 {
			return nil, fmt.Errorf("阶段 %q 格式错误，应为 并发:QPS:时长[:爬坡]", p)
		}
		conc, err := strconv.Atoi(f[0])
		if err != nil || conc <= 0 {
			return nil, fmt.Errorf("阶段 %q 并发非法", p)
		}
		qps, err := strconv.Atoi(f[1])
		if err != nil || qps < 0 {
			return nil, fmt.Errorf("阶段 %q QPS 非法", p)
		}
		dur, err := time.ParseDuration(f[2])
		if err != nil || dur <= 0 {
			return nil, fmt.Errorf("阶段 %q 时长非法: %v", p, err)
		}
		st := Stage{
			Name:        fmt.Sprintf("stage-%d", i+1),
			Concurrency: conc,
			QPS:         qps,
			Duration:    dur,
		}
		if len(f) == 4 {
			ramp, err := time.ParseDuration(f[3])
			if err != nil || ramp < 0 {
				return nil, fmt.Errorf("阶段 %q 爬坡非法: %v", p, err)
			}
			st.RampUp = ramp
		}
		out = append(out, st)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有解析到有效阶段")
	}
	return out, nil
}
