package reporter

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"mouding/global"
	"mouding/perf"
)

// JSON 把结果写成 JSON 文件，便于 CI 归档与历史对比。
type JSON struct {
	path    string
	cfg     *global.Config
	started time.Time
}

// NewJSON 创建 JSON 输出；path 为空时不做任何事。
func NewJSON(path string) *JSON { return &JSON{path: path} }

// Name 实现 Reporter。
func (j *JSON) Name() string { return "json" }

// Start 实现 Reporter。
func (j *JSON) Start(ctx context.Context, cfg *global.Config, st *perf.Stats) {
	j.cfg = cfg
	j.started = time.Now()
}

type jsonReport struct {
	Tool       string        `json:"tool"`
	Version    string        `json:"version"`
	Commit     string        `json:"commit"`
	StartedAt  time.Time     `json:"started_at"`
	FinishedAt time.Time     `json:"finished_at"`
	Target     string        `json:"target"`
	Case       string        `json:"case"`
	Config     jsonConfig    `json:"config"`
	Result     perf.Snapshot `json:"result"`
}

type jsonConfig struct {
	Concurrency int    `json:"concurrency"`
	QPS         int    `json:"qps"`
	DurationMS  int64  `json:"duration_ms"`
	KeepAliveMS int64  `json:"keep_alive_ms"`
	TimeoutMS   int64  `json:"timeout_ms"`
	UID         string `json:"uid"`
	Version     string `json:"client_version"`
	Stages      string `json:"stages,omitempty"`
}

// Finish 实现 Reporter。
func (j *JSON) Finish(s perf.Snapshot) error {
	if j.path == "" {
		return nil
	}
	rep := jsonReport{
		Tool:       "mouding-stress",
		Version:    global.Version,
		Commit:     global.Commit,
		StartedAt:  j.started,
		FinishedAt: time.Now(),
		Case:       "login",
		Result:     s,
	}
	if j.cfg != nil {
		rep.Target = j.cfg.Addr()
		rep.Case = j.cfg.Case
		rep.Config = jsonConfig{
			Concurrency: j.cfg.Concurrency,
			QPS:         j.cfg.QPS,
			DurationMS:  j.cfg.Duration.Milliseconds(),
			KeepAliveMS: j.cfg.KeepAlive.Milliseconds(),
			TimeoutMS:   j.cfg.Timeout.Milliseconds(),
			UID:         j.cfg.AccountID(),
			Version:     j.cfg.Version,
			Stages:      j.cfg.Stages,
		}
	}
	buf, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(j.path, buf, 0o644); err != nil {
		return fmt.Errorf("写 JSON 报告失败: %w", err)
	}
	return nil
}
