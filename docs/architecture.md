# 架构说明

## 1. 分层

```
┌──────────────────────────────────────────────────────────────┐
│ cmd/mdtx          CLI、参数校验、装配、信号处理                │
├──────────────────────────────────────────────────────────────┤
│ vector            压测向量与调度（阶段、并发、限流、爬坡）      │
│ reporter          结果输出（控制台 / JSON）                    │
├──────────────────────────────────────────────────────────────┤
│ gamecase          用例（登录）+ 本地模拟服（仅自测）           │
├──────────────────────────────────────────────────────────────┤
│ module            连接、会话状态、收发编排、保活               │
├──────────────────────────────────────────────────────────────┤
│ gameproto         业务消息编解码                               │
│ proto             帧编解码、TLV、读缓冲                        │
├──────────────────────────────────────────────────────────────┤
│ encrypt           混淆层（C++ / Go 双后端）                    │
│ perf              指标                                         │
│ tool / logger / global   基础设施                              │
└──────────────────────────────────────────────────────────────┘
```

依赖规则：**只向下依赖**。`vector` 依赖 `gamecase.Case` 接口而不是具体用例；
`proto` 不 import `encrypt`，混淆只在 `module` 的收发边界发生。

## 2. 一次登录的数据流

```
vector.worker
   │ ① limiter.Acquire（令牌桶 + 并发信号量）
   ▼
gamecase.LoginCase.Run
   │ ② module.Client.Connect        → net.Dial
   │ ③ module.Client.Handshake      → 明文帧 → 解析 V1/V2 → encrypt.New(V1^V2)
   │ ④ module.Client.Login          → 加密登录 + 设备上报 → 等 1296 → 解析昵称
   │ ⑤ KeepAlive（可选）            → 3s 心跳 + 处理服务端 type=1 并 ACK
   ▼
perf.Stats（成功/失败、握手/登录延迟、字节与帧计数）
   ▼
reporter.Console / reporter.JSON
```

## 3. 线程模型

| 组件 | 协程 |
|------|------|
| 调度器 | 每阶段启 N 个 worker（N=并发） |
| worker | 串行循环：限流 → 一条连接的生命周期 → 记录指标 |
| 单连接 | 一个读循环（用例内同步读，或 KeepAlive 的读协程）+ 互斥写 |
| reporter | 一个进度协程（1s tick） |

一条连接同一时刻只有一个读协程，`Conn.writeMu` 保证写不交错。

## 4. 关键状态

`module.Conn` 维护：

* `cipher`：握手后设置的混淆器（读写各持锁）；
* `lastRecv`：已收到的最大服务端可靠序号（原子）；
* `lastAcked`：已确认到的序号，避免重复发 ACK；
* `seqOut`：本端可靠序号。

`module.Client` 维护握手结果、心跳计数器、昵称。

## 5. 扩展点

| 需求 | 入口 |
|------|------|
| 新用例 | 实现 `gamecase.Case` + `Register()` |
| 新消息 | `gameproto/` 加编解码 + `msg.go` 注册 |
| 新指标 | `perf` 加原子计数 + `Snapshot` 字段 |
| 新输出 | 实现 `reporter.Reporter` |
| 换 IO 模型 | 替换 `module.Conn` 的收发实现，保持 `Send/ReadFrame` 语义 |

## 6. 错误处理约定

* 连接/握手/登录失败都向上返回 error，由 worker 统一归类（`gamecase.Classify`）；
* 阶段到期导致的 `context` 取消**不计入失败**，也不计入尝试次数；
* 读到非法长度（`proto.Corrupt`）直接判连接不可用，交给上层重连（下次用例新建连接）。
