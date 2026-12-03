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

// 服务端拒绝登录时，应返回带错误码的 LoginError，而不是干等超时。
func TestLoginRejected(t *testing.T) {
	srv, err := NewMockServer("127.0.0.1:0", MockOptions{RejectLogin: 14})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	host, portStr, _ := net.SplitHostPort(srv.Addr())
	port, _ := strconv.Atoi(portStr)

	cfg := global.Default()
	cfg.Host, cfg.Port = host, port
	cfg.UID = "258494524"
	cfg.Timeout = 3 * time.Second

	st := perf.New()
	st.Start()
	cs, _ := Get("login")

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	_, err = cs.Run(ctx, cfg, st)
	if err == nil {
		t.Fatal("应返回登录拒绝错误")
	}
	if !strings.Contains(err.Error(), "code=14") {
		t.Fatalf("错误信息应包含错误码: %v", err)
	}
	if st.Snapshot().LoginFail != 1 {
		t.Fatal("登录失败计数应为 1")
	}
}
