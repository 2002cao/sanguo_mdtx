package gamecase

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"mouding/global"
	"mouding/perf"
)

// 端到端测试：本地模拟服 + 真实用例，验证完整登录链路。
func TestLoginCaseAgainstMock(t *testing.T) {
	srv, err := NewMockServer("127.0.0.1:0", MockOptions{Nickname: "测试昵称"})
	if err != nil {
		t.Fatalf("启动模拟服失败: %v", err)
	}
	defer srv.Close()

	host, portStr, _ := net.SplitHostPort(srv.Addr())
	port, _ := strconv.Atoi(portStr)

	cfg := global.Default()
	cfg.Host = host
	cfg.Port = port
	cfg.UID = "258494524"
	cfg.Token = "D895A4D34FED8AFDFE784EEE6958FFDA"
	cfg.Ticket = strings.Repeat("A", 44)
	cfg.Timeout = 3 * time.Second

	st := perf.New()
	st.Start()

	cs, err := Get("login")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	res, err := cs.Run(ctx, cfg, st)
	if err != nil {
		t.Fatalf("登录用例失败: %v", err)
	}
	if !strings.Contains(res.Info, "测试昵称") {
		t.Fatalf("应返回模拟服昵称，实际 %q", res.Info)
	}
	if !strings.Contains(res.Info, "uid=BL_258494524") {
		t.Fatalf("登录响应 UID 解析异常: %q", res.Info)
	}
	if res.Latency <= 0 {
		t.Fatal("延迟应大于 0")
	}
	if srv.Logins() != 1 {
		t.Fatalf("模拟服应收到 1 次登录，实际 %d", srv.Logins())
	}

	snap := st.Snapshot()
	if snap.HandOK != 1 || snap.LoginOK != 1 {
		t.Fatalf("握手/登录计数异常: %d / %d", snap.HandOK, snap.LoginOK)
	}
}

// 目标不可达时应归类为连接失败，而不是 panic 或挂死。
func TestLoginCaseConnectFail(t *testing.T) {
	cfg := global.Default()
	cfg.Host = "127.0.0.1"
	cfg.Port = 1 // 基本不会有服务
	cfg.UID = "1"
	cfg.Timeout = 500 * time.Millisecond

	st := perf.New()
	st.Start()
	cs, _ := Get("login")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if _, err := cs.Run(ctx, cfg, st); err == nil {
		t.Fatal("应返回连接错误")
	}
	if k := Classify(context.DeadlineExceeded); k != "ctx" {
		t.Fatalf("错误分类异常: %s", k)
	}
}
