package vector

import (
	"testing"
	"time"
)

func TestParseStages(t *testing.T) {
	st, err := ParseStages("4:200:30s,8:400:60s:10s")
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 2 {
		t.Fatalf("阶段数 %d", len(st))
	}
	if st[0].Concurrency != 4 || st[0].QPS != 200 || st[0].Duration != 30*time.Second {
		t.Fatalf("阶段 1 解析错误: %+v", st[0])
	}
	if st[1].RampUp != 10*time.Second {
		t.Fatalf("爬坡解析错误: %+v", st[1])
	}
	if _, err := ParseStages("bad"); err == nil {
		t.Fatal("非法格式应报错")
	}
	if _, err := ParseStages("0:100:10s"); err == nil {
		t.Fatal("并发为 0 应报错")
	}
}
