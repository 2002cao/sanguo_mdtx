# mouding-stress —— 《谋定天下》协议压测框架（Go）

一个**分层、可扩展**的游戏协议压测框架，内置登录场景，支持 C++/Go 双解密后端、
令牌桶限流、多阶段加压、延迟直方图与 JSON 报告。

> ⚠️ **使用边界**：本框架只用于**自有或已获书面授权**的环境（自建私服、测试服、QA 环境）。
> 代码默认只允许压测 `127.0.0.1` / `localhost`；对任何远程目标必须显式加 `-authorized`
> 声明已获得授权。请勿用于未授权的第三方服务。

---

## 1. 目录结构

```
mouding/
├── cmd/
│   ├── mdtx/            # 压测入口（CLI）
│   └── mocklogin/       # 本地模拟登录服（自测用，不连真实服务）
├── global/              # 全局配置、协议常量、构建信息（最底层，无内部依赖）
├── logger/              # 分级结构化日志（log/slog 封装）
├── tool/                # 令牌桶、限流器、字节工具、随机数
├── encrypt/             # 报文体混淆层：C++（cgo）+ 纯 Go 回退
│   ├── cpp/             # C++ 实现（decrypt.hpp / decrypt.cpp 自测）
│   └── decrypt_cpp.cpp  # cgo 的 C ABI 桥接
├── proto/               # 帧编解码、TLV 读写、读缓冲（不感知业务）
├── gameproto/           # 业务消息：握手 / 登录 / 设备上报 / 心跳
├── module/              # 连接、会话状态（seq/ack/密钥）、客户端编排
├── gamecase/            # 用例抽象 + 登录用例 + 本地模拟服
├── vector/              # 压测向量（阶段/并发/QPS/爬坡）与调度
├── perf/                # 计数器、延迟直方图、快照
├── reporter/            # 控制台实时进度 + 汇总 + JSON 报告
├── scripts/             # 构建、环境注入、免抓包凭证提取脚本
└── docs/                # 协议说明与架构说明
```

## 2. 分层与依赖方向

```
        cmd/mdtx
           │
   ┌───────┴────────┐
 vector ────────► gamecase ──────► module ──────► gameproto ──────► proto
   │                 │               │                │              │
   │                 │               ├──────► encrypt ───────────────┘
   │                 │               ├──────► perf
   └──────► tool ◄───┴───────────────┴──────► logger ──────► global
```

规则：

* **只允许上层依赖下层**，同层之间通过 `gamecase.Case` 这类接口解耦；
* `global` 最底层，只放常量与配置类型；
* `proto` 不 import `encrypt`（帧编码保持纯字节，混淆由 `module` 在收发边界完成）；
* `vector` 只认 `gamecase.Case` 接口，新增用例无需改调度器。

## 3. 快速开始（最安全：本地模拟服）

```bash
# 终端 1：启动模拟登录服
go run ./cmd/mocklogin -addr 127.0.0.1:20060

# 终端 2：压测
go run ./cmd/mdtx -host 127.0.0.1 -port 20060 -uid 258494524 \
    -c 4 -qps 30 -d 30s -report report.json
```

输出示例：

```
   6.0s  TPS   30.31  ok    182  fail     0  p50      8ms  p99      12ms  流量 81 KB/22 KB
────────────────────────────────────────────────────────
压测结果汇总
────────────────────────────────────────────────────────
  运行时长                   6s
  尝试 / 成功 / 失败           182 / 182 / 0
  成功率                    100.00%
  吞吐 TPS                 30.31
  ...
```

### 3.1 Windows 工具链（本机已装好）

通过 winget 安装了 WinLibs MinGW-w64：

| 项 | 值 |
|----|-----|
| 包 ID | `BrechtSanders.WinLibs.POSIX.UCRT` |
| 版本 | g++ (MinGW-W64 x86_64-ucrt-posix-seh) **16.2.0** |
| 位置 | `%LOCALAPPDATA%\Microsoft\WinGet\Packages\BrechtSanders.WinLibs.POSIX.UCRT_*\mingw64\bin` |
| PATH | 已写入用户 PATH |

使用要点：

* **新开的终端**直接就有 `g++`；
* 已经打开的终端 / IDE 继承的是安装前的环境，执行 `. .\scripts\env.ps1`（注意前面的点）即可；
* `scripts\build.ps1 -Cgo` 会自己去找 g++，不依赖当前 PATH。

```powershell
. .\scripts\env.ps1        # 注入 PATH + CGO_ENABLED=1
g++ --version              # 16.2.0
go env CGO_ENABLED         # 1
```

重装 / 卸载：

```powershell
winget install --id BrechtSanders.WinLibs.POSIX.UCRT -e
winget uninstall --id BrechtSanders.WinLibs.POSIX.UCRT
```

C++ 实现可脱离 Go 单独验证：

```powershell
cd encrypt
g++ -std=c++17 -O2 -I. cpp\decrypt.cpp -DMDTX_STANDALONE -o cpp_selftest.exe
.\cpp_selftest.exe     # [ OK ] derive key / decode body / frame type → ALL PASS
```

### 3.2 免抓包取凭证（读客户端日志）

bilibili 客户端的登录凭证会明文写入本地日志，无需抓包即可提取：

```
D:\bilibili Game\NSLG\NSLG Game\LocalPersistentData\logs_1_*.txt
```

脚本取「最新日志里最后一次成功登录」：

```bash
# 输出可 eval 的变量
eval "$(python scripts/extract-login-from-log.py)"
./bin/mdtx.exe -host 47.101.186.175 -port 20010 \
    -uid "$MDTX_UID" -token "$MDTX_TOKEN" -ticket "$MDTX_TICKET" -ts "$MDTX_TS" \
    -keepalive 24h -ping 3s -once -authorized

# 或直接生成一条完整命令
python scripts/extract-login-from-log.py --command --keepalive 24h

# 指定日志目录/文件；JSON 输出
python scripts/extract-login-from-log.py --dir "D:\bilibili Game\NSLG\NSLG Game\LocalPersistentData" --format json
```

日志字段对应关系：

| mdtx 参数 | 日志行 |
|-----------|--------|
| `-uid` / `-token` | `Account:white_list_check <token> BL_<uid> <avatarId>` |
| `-ticket` | `OnDefPropertiesChanged token <base64>` |
| `-ts` | `OnDefPropertiesChanged timestamp <unix>` |
| `-ver` | `Restart patch begin ... 1.39.2@<hash>` / `Client version is ...` 的最后一个版本号（取最新日志，见下方兜底） |

版本兜底：`-ver` 与凭证解耦，始终取**最新**来源——依次尝试按 mtime 排序的最新日志（含补丁日志 `patch_log_1.txt`）、环境变量 `NSLG_VER`、脚本内置默认值；也可用 `--ver` 强制指定。这样更新后客户端还没重新登录时，凭证仍可取自旧日志，而版本用新版本，避免 `code=102`。

ticket 有效期 = 客户端登录时刻 + 5 小时；过期后脚本会提示，需要在客户端重新登录一次。
日志含账号凭证，请勿提交到版本库或外发。

### 3.3 一键挂机

自动取票 + 后台保活，断线后会重新读日志换票再重连：

```powershell
.\scripts\afk.cmd              # 后台启动
.\scripts\afk.cmd status       # 查看状态
.\scripts\afk.cmd stop         # 停止
```

Git Bash：

```bash
bash scripts/afk.sh            # 后台启动
bash scripts/afk.sh -f         # 前台运行（Ctrl+C 停止）
bash scripts/afk.sh --dry-run  # 只取票并打印命令，不登录
```

行为：

* 每次重连都会重新执行 `extract-login-from-log.py`，最新日志里有未过期 ticket 就能自动续；
* 自动读取日志里的 bundle 版本作为 `-ver`（当前 `1.39.2`，取最新日志/`patch_log_1.txt`，可用 `NSLG_VER` 兜底）；版本不匹配时服务端会回 `code=102`；
* ticket 过期或服务端回 `code=14` 时自动停止，需要客户端重新登录一次；
* 日志：`logs/afk-loop.out`、`logs/afk-run.out`、`logs/afk-retry.log`、`logs/afk-<日期>.log`；
* 目标与参数可用环境变量覆盖：`MDTX_HOST`、`MDTX_PORT`、`MDTX_KEEPALIVE`、`MDTX_PING`、`NSLG_LOG_DIR`。

## 4. 命令行参数

| 参数 | 说明 | 默认 |
|------|------|------|
| `-host` | 目标地址（必填） | — |
| `-port` | 目标端口 | 20060 |
| `-case` | 用例名，`-list` 可查看 | login |
| `-c` | 并发连接数 | 1 |
| `-qps` | 全局 QPS 上限，0=不限 | 1 |
| `-d` | 压测时长 | 10s |
| `-stages` | 多阶段，如 `4:200:30s,8:400:60s:10s`（并发:QPS:时长[:爬坡]） | — |
| `-timeout` | 单步超时 | 5s |
| `-keepalive` | 登录后保持连接时长 | 0 |
| `-ping` | 心跳间隔 | 3s |
| `-uid` / `-token` / `-ticket` | 账号参数 | — |
| `-ver` | 登录请求里的客户端版本；与当前 bundle 版本不一致时服务端回 `code=102` | 1.39.0 |
| `-ts` | 登录请求时间戳；**重放抓包时必须用原值**，否则服务端回 `code=14` | now+5h |
| `-report` | JSON 报告路径 | — |
| `-logfile` | 日志文件路径（默认 `logs/mdtx-<时间>.log`） | 自动 |
| `-once` | 只执行一次用例（单发验证，不循环加压） | false |
| `-authorized` | 确认已获授权（非本地目标必填） | false |
| `-v` | 调试日志 | false |

## 5. 三个核心技术点

### 5.1 双解密后端（C++ / Go）

协议报文体 = 明文与 8 字节密钥循环异或；密钥来自握手 `V1 XOR V2`。

* **C++ 后端**：`encrypt/cpp/decrypt.hpp` 实现算法，`decrypt_cpp.cpp` 暴露 C ABI，cgo 调用；
* **纯 Go 回退**：`encrypt/xor.go`，逐 8 字节展开，与 C++ 等价；
* `encrypt.New()` 自动选择：cgo 可用时用 C++，否则回退 Go，并在日志里打印 `backend`。

启用 C++ 后端（Windows 已装好 MinGW-w64，见 §3.1）：

```powershell
. .\scripts\env.ps1          # 当前会话注入 PATH + CGO_ENABLED=1
.\scripts\build.ps1 -Cgo     # 自动定位 g++ 并构建（不依赖 PATH）
```

Linux / macOS：

```bash
sudo apt install g++          # 或 xcode-select --install
CGO_ENABLED=1 go build ./cmd/mdtx
```

C++ 实现可独立编译自测（不依赖 Go）：

```bash
g++ -std=c++17 -O2 -I. encrypt/cpp/decrypt.cpp -DMDTX_STANDALONE -o cpp_selftest
./cpp_selftest        # 用真实抓包数据断言：V1^V2、解帧
```

### 5.2 令牌桶 + 限流器

* `tool/tokenbucket.go`：标准令牌桶（容量、补充速率、`Wait(ctx)` 支持取消）；
* `tool/limiter.go`：把 **全局速率**、**并发信号量**、**单连接节奏** 三者组合；
* 调度器每个阶段独立建限流器，阶段结束即释放。

桶容量取 `qps/10`（约 100 ms 的量），既吸收启动抖动，又让实测 TPS 贴近设定值。

### 5.3 多阶段向量

```
-stages "4:200:30s,8:400:60s:10s"
        └ 4 并发、200 QPS、30 秒
                        └ 8 并发、400 QPS、60 秒、10 秒爬坡
```


### 5.4 真实服验证记录（2026-11-29 19:32）

用 19:26 抓包里的 token + ticket + **原时间戳**单发一次，登录成功：

```
握手完成   key=901cef991fcd0800  backend=cpp
登录成功   uid=BL_258494524 nickname=羊肉窖藏白酒  用时 169.9ms
```

关键教训：

* `code=14` 不是协议错误，而是**登录请求里的 4 字节时间戳与 ticket 不匹配**；
* 同一 ticket + 原时间戳可以重放通过（说明 ticket 在有效期内可复用，5 小时窗口）；
* 报文其余字段必须与抓包逐字节一致（我们做过 diff：只有时间戳 2 字节不同）。
* **2026-12-02 版本校验**：`-ver 1.39.0` / `1.39.0.0` 均返回 `code=102`（认证失败），
  必须与客户端当前 bundle 版本一致（当天为 `1.39.1`）。§3.2 的脚本会自动从日志提取该版本。

```powershell
.\bin\mdtx.exe -host 101.133.147.199 -port 20070 -uid 258494524 \
    -token <token> -ticket <ticket> -ts <抓包里的时间戳> \
    -once -authorized -v -log debug
```

## 6. 指标与报告

* 计数器：尝试/成功/失败/超时、连接/握手/登录成功失败、收发帧与字节；
* 延迟直方图：固定分桶，输出 min/avg/p50/p90/p99/p999；
* 控制台：每秒一行实时进度 + 结束汇总；
* JSON：`-report report.json`，字段带 snake_case tag，便于 CI 归档与趋势对比。

## 7. 扩展方式

| 想做什么 | 怎么做 |
|----------|--------|
| 新增场景（如进图、战斗） | 在 `gamecase/` 实现 `Case` 接口并 `Register`，`-case` 即可选用 |
| 新增消息结构 | 在 `gameproto/` 加编解码函数，在 `msg.go` 注册消息名 |
| 新增加压曲线 | 用 `-stages`，或在 `vector/` 里构造多阶段 `Vector` |
| 新增输出 | 实现 `reporter.Reporter`，在 `cmd/mdtx` 里追加到 `reporter.Multi` |
| 替换网络层 | `module.Conn` 已把收发/会话状态收敛，替换成异步 IO 只需保持接口 |

## 8. 测试

```bash
go test ./...          # 单元测试 + 本地模拟服端到端登录测试
go vet ./...
go test -bench . ./encrypt
```

覆盖点：

* `encrypt`：真实抓包 V1/V2 → 期望密钥、真实密文解密断言、往返；
* `proto`：帧编解码、半包/粘包、TLV 往返、越界；
* `gameproto`：握手/登录请求字节布局（与抓包逐字节比对）、登录响应解析；
* `tool`：令牌桶速率、上下文取消、限流器并发上限；
* `gamecase`：起模拟服跑完整登录，断言昵称与计数；连接失败归类。

## 9. 已知边界

* 只实现了**登录阶段**：登录成功后仅做心跳保活，不进入场景；
* 登录请求里的 `ticket`、`token` 可用 §3.2 从客户端日志自动提取（无需抓包），或自行准备（来自账号体系）；
* 真实服对同一账号可能有多开限制，压测建议使用测试账号池（后续可在 `gamecase` 里加账号轮转）。
