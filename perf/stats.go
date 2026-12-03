// Package perf 负责压测指标：计数器、延迟直方图、错误分类与快照。
//
// 设计原则：写入路径尽量轻（原子操作 + 细粒度锁），读路径生成不可变快照，
// 供 reporter 与 vector 消费。
package perf

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// 延迟直方图的分桶上界（毫秒）。
var bucketBoundsMS = []float64{
	0.5, 1, 2, 3, 5, 8, 12, 20, 30, 50, 80, 120, 200, 300,
	500, 800, 1200, 2000, 3000, 5000, 10000,
}

// Histogram 是固定分桶的延迟直方图。
type Histogram struct {
	mu      sync.Mutex
	counts  []uint64
	count   uint64
	sumMS   float64
	maxMS   float64
	minMS   float64
	hasData bool
}

// NewHistogram 创建直方图。
func NewHistogram() *Histogram {
	return &Histogram{counts: make([]uint64, len(bucketBoundsMS)+1)}
}

// Observe 记录一次延迟。
func (h *Histogram) Observe(d time.Duration) {
	ms := float64(d.Microseconds()) / 1000.0
	idx := sort.SearchFloat64s(bucketBoundsMS, ms)
	h.mu.Lock()
	h.counts[idx]++
	h.count++
	h.sumMS += ms
	if ms > h.maxMS || !h.hasData {
		h.maxMS = ms
	}
	if ms < h.minMS || !h.hasData {
		h.minMS = ms
	}
	h.hasData = true
	h.mu.Unlock()
}

// Bucket 是一个直方图桶。
type Bucket struct {
	UpperMS float64
	Count   uint64
}

// HistSnapshot 是直方图的只读快照。
type HistSnapshot struct {
	Count  uint64   `json:"count"`
	SumMS  float64  `json:"sum_ms"`
	MinMS  float64  `json:"min_ms"`
	MaxMS  float64  `json:"max_ms"`
	AvgMS  float64  `json:"avg_ms"`
	P50    float64  `json:"p50_ms"`
	P90    float64  `json:"p90_ms"`
	P99    float64  `json:"p99_ms"`
	P999   float64  `json:"p999_ms"`
	Bucket []Bucket `json:"buckets,omitempty"`
}

// Snapshot 生成快照。
func (h *Histogram) Snapshot() HistSnapshot {
	h.mu.Lock()
	counts := make([]uint64, len(h.counts))
	copy(counts, h.counts)
	s := HistSnapshot{
		Count: h.count, SumMS: h.sumMS, MinMS: h.minMS, MaxMS: h.maxMS,
	}
	h.mu.Unlock()

	if s.Count > 0 {
		s.AvgMS = s.SumMS / float64(s.Count)
	}
	for i, c := range counts {
		upper := 0.0
		if i < len(bucketBoundsMS) {
			upper = bucketBoundsMS[i]
		} else {
			upper = s.MaxMS
		}
		s.Bucket = append(s.Bucket, Bucket{UpperMS: upper, Count: c})
	}
	s.P50 = percentile(counts, s.Count, 0.50, s.MaxMS)
	s.P90 = percentile(counts, s.Count, 0.90, s.MaxMS)
	s.P99 = percentile(counts, s.Count, 0.99, s.MaxMS)
	s.P999 = percentile(counts, s.Count, 0.999, s.MaxMS)
	return s
}

func percentile(counts []uint64, total uint64, p float64, maxMS float64) float64 {
	if total == 0 {
		return 0
	}
	target := uint64(float64(total) * p)
	if target == 0 {
		target = 1
	}
	var cum uint64
	for i, c := range counts {
		cum += c
		if cum >= target {
			if i < len(bucketBoundsMS) {
				return bucketBoundsMS[i]
			}
			return maxMS
		}
	}
	return maxMS
}

// Stats 汇总一次压测的全部指标。
type Stats struct {
	start time.Time

	attempts atomic.Int64
	success  atomic.Int64
	fail     atomic.Int64
	timeout  atomic.Int64

	connOK    atomic.Int64
	connFail  atomic.Int64
	handOK    atomic.Int64
	handFail  atomic.Int64
	loginOK   atomic.Int64
	loginFail atomic.Int64

	bytesIn   atomic.Int64
	bytesOut  atomic.Int64
	framesIn  atomic.Int64
	framesOut atomic.Int64

	latency   *Histogram // 单次完整用例耗时
	handshake *Histogram
	login     *Histogram

	errMu sync.Mutex
	errs  map[string]int64
}

// New 创建指标集合。
func New() *Stats {
	return &Stats{
		start:     time.Now(),
		latency:   NewHistogram(),
		handshake: NewHistogram(),
		login:     NewHistogram(),
		errs:      make(map[string]int64),
	}
}

// Start 重置开始时间。
func (s *Stats) Start() { s.start = time.Now() }

// Elapsed 返回已运行时长。
func (s *Stats) Elapsed() time.Duration { return time.Since(s.start) }

// AddAttempt 记录一次用例尝试。
func (s *Stats) AddAttempt() { s.attempts.Add(1) }

// AddSuccess 记录成功。
func (s *Stats) AddSuccess(d time.Duration) {
	s.success.Add(1)
	s.latency.Observe(d)
}

// AddFailure 记录失败（含错误分类）。
func (s *Stats) AddFailure(kind string) {
	s.fail.Add(1)
	if kind != "" {
		s.errMu.Lock()
		s.errs[kind]++
		s.errMu.Unlock()
	}
}

// AddTimeout 记录超时。
func (s *Stats) AddTimeout(kind string) {
	s.timeout.Add(1)
	s.AddFailure("timeout:" + kind)
}

// ConnOK/ConnFail/HandshakeOK/...
func (s *Stats) ConnOK()   { s.connOK.Add(1) }
func (s *Stats) ConnFail() { s.connFail.Add(1) }
func (s *Stats) HandshakeOK(d time.Duration) {
	s.handOK.Add(1)
	s.handshake.Observe(d)
}
func (s *Stats) HandshakeFail() { s.handFail.Add(1) }
func (s *Stats) LoginOK(d time.Duration) {
	s.loginOK.Add(1)
	s.login.Observe(d)
}
func (s *Stats) LoginFail() { s.loginFail.Add(1) }

// AddBytesIn/Out 累计流量。
func (s *Stats) AddBytesIn(n int)  { s.bytesIn.Add(int64(n)) }
func (s *Stats) AddBytesOut(n int) { s.bytesOut.Add(int64(n)) }

// AddFrameIn/Out 累计帧数。
func (s *Stats) AddFrameIn()  { s.framesIn.Add(1) }
func (s *Stats) AddFrameOut() { s.framesOut.Add(1) }

// Snapshot 是 Stats 的只读快照。
type Snapshot struct {
	ElapsedMS   int64            `json:"elapsed_ms"`
	Attempts    int64            `json:"attempts"`
	Success     int64            `json:"success"`
	Fail        int64            `json:"fail"`
	Timeout     int64            `json:"timeout"`
	ConnOK      int64            `json:"conn_ok"`
	ConnFail    int64            `json:"conn_fail"`
	HandOK      int64            `json:"handshake_ok"`
	HandFail    int64            `json:"handshake_fail"`
	LoginOK     int64            `json:"login_ok"`
	LoginFail   int64            `json:"login_fail"`
	BytesIn     int64            `json:"bytes_in"`
	BytesOut    int64            `json:"bytes_out"`
	FramesIn    int64            `json:"frames_in"`
	FramesOut   int64            `json:"frames_out"`
	TPS         float64          `json:"tps"`
	SuccessRate float64          `json:"success_rate"`
	Latency     HistSnapshot     `json:"latency"`
	Handshake   HistSnapshot     `json:"handshake"`
	Login       HistSnapshot     `json:"login"`
	Errors      map[string]int64 `json:"errors"`
}

// Snapshot 生成快照。
func (s *Stats) Snapshot() Snapshot {
	el := s.Elapsed()
	sn := Snapshot{
		ElapsedMS: el.Milliseconds(),
		Attempts:  s.attempts.Load(),
		Success:   s.success.Load(),
		Fail:      s.fail.Load(),
		Timeout:   s.timeout.Load(),
		ConnOK:    s.connOK.Load(),
		ConnFail:  s.connFail.Load(),
		HandOK:    s.handOK.Load(),
		HandFail:  s.handFail.Load(),
		LoginOK:   s.loginOK.Load(),
		LoginFail: s.loginFail.Load(),
		BytesIn:   s.bytesIn.Load(),
		BytesOut:  s.bytesOut.Load(),
		FramesIn:  s.framesIn.Load(),
		FramesOut: s.framesOut.Load(),
		Latency:   s.latency.Snapshot(),
		Handshake: s.handshake.Snapshot(),
		Login:     s.login.Snapshot(),
		Errors:    make(map[string]int64),
	}
	if el > 0 {
		sn.TPS = float64(sn.Success) / el.Seconds()
	}
	if total := sn.Success + sn.Fail; total > 0 {
		sn.SuccessRate = float64(sn.Success) / float64(total) * 100
	}
	s.errMu.Lock()
	for k, v := range s.errs {
		sn.Errors[k] = v
	}
	s.errMu.Unlock()
	return sn
}
