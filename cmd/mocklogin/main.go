// Command mocklogin 启动一个本地模拟登录服，用于框架自测与联调。
//
// 它复刻真实协议（明文握手 → V1/V2 → 循环异或 → 登录响应），
// 但**不连接任何真实服务器**，也不包含真实账号数据。
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mouding/gamecase"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:20060", "监听地址")
	nick := flag.String("nick", "羊肉窖藏白酒", "登录响应返回的昵称")
	cost := flag.Duration("cost", 5*time.Millisecond, "模拟登录处理耗时")
	flag.Parse()

	srv, err := gamecase.NewMockServer(*addr, gamecase.MockOptions{
		Nickname:  *nick,
		LoginCost: *cost,
		Verbose:   true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "启动模拟服失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("模拟登录服已启动: %s（Ctrl+C 退出）\n", srv.Addr())

	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	_ = srv.Close()
	fmt.Printf("已关闭，处理登录请求 %d 次\n", srv.Logins())
}
