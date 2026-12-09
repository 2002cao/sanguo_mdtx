#!/usr/bin/env bash
# 一键挂机：自动从 NSLG 客户端日志取票据，登录并长保活；断线后重新取票重连。
#
# 用法（Git Bash）：
#   bash scripts/afk.sh              # 后台启动
#   bash scripts/afk.sh status       # 查看状态
#   bash scripts/afk.sh stop         # 停止
#   bash scripts/afk.sh -f           # 前台运行（Ctrl+C 停止）
#   bash scripts/afk.sh --dry-run    # 只取票并打印将要执行的命令，不登录
#
# 可用环境变量覆盖：
#   MDTX_HOST=47.101.186.175  MDTX_PORT=20010
#   MDTX_KEEPALIVE=24h        MDTX_PING=3s
#   MDTX_VER=1.39.2           NSLG_LOG_DIR=<客户端日志目录>
#   （未设 MDTX_VER 时自动用脚本从最新日志提取的版本）
set -u

SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SELF_DIR/.." && pwd)"
cd "$ROOT" || exit 1

HOST="${MDTX_HOST:-47.101.186.175}"
PORT="${MDTX_PORT:-20010}"
KEEP="${MDTX_KEEPALIVE:-24h}"
PING="${MDTX_PING:-3s}"
VER_OVERRIDE="${MDTX_VER:-}"
VER="${VER_OVERRIDE:-}"

LOOP_LOG="$ROOT/logs/afk-loop.out"
RUN_LOG="$ROOT/logs/afk-run.out"
RETRY_LOG="$ROOT/logs/afk-retry.log"
LOOP_PID="$ROOT/logs/afk.pid"
CHILD_PID="$ROOT/logs/afk-child.pid"

mkdir -p "$ROOT/logs"

PY=""
for c in python python3; do
    if command -v "$c" >/dev/null 2>&1; then PY="$c"; break; fi
done

die() { echo "[afk] $*" >&2; exit 1; }

pid_alive() {
    [ -n "${1:-}" ] && kill -0 "$1" 2>/dev/null
}

read_pid() { [ -f "$1" ] && tr -dc '0-9' <"$1" || true; }

stop_all() {
    local lp cp
    lp="$(read_pid "$LOOP_PID")"
    cp="$(read_pid "$CHILD_PID")"
    [ -n "$lp" ] && kill "$lp" 2>/dev/null || true
    [ -n "$cp" ] && kill "$cp" 2>/dev/null || true
    sleep 1
    [ -n "$cp" ] && pid_alive "$cp" && kill -9 "$cp" 2>/dev/null || true
    [ -n "$lp" ] && pid_alive "$lp" && kill -9 "$lp" 2>/dev/null || true
    rm -f "$LOOP_PID" "$CHILD_PID"
    echo "[afk] stopped"
}

show_status() {
    local lp cp
    lp="$(read_pid "$LOOP_PID")"
    cp="$(read_pid "$CHILD_PID")"
    if pid_alive "$lp"; then echo "[afk] loop: running (pid $lp)"; else echo "[afk] loop: not running"; fi
    if pid_alive "$cp"; then echo "[afk] mdtx: running (pid $cp)"; else echo "[afk] mdtx: not running"; fi
    echo "--- retry log ---"
    tail -n 5 "$RETRY_LOG" 2>/dev/null || echo "(empty)"
    echo "--- last progress ---"
    tr '\r' '\n' <"$RUN_LOG" 2>/dev/null | tail -n 3 || true
}

extract_creds() {
    [ -n "$PY" ] || die "未找到 python，请先安装 Python 3"
    local out
    out="$("$PY" -I "$ROOT/scripts/extract-login-from-log.py" 2>>"$LOOP_LOG")" || return 1
    eval "$out"
    # 版本优先级：MDTX_VER 环境变量 > 脚本提取的最新 bundle 版本 > 脚本内置默认值
    if [ -n "$VER_OVERRIDE" ]; then VER="$VER_OVERRIDE"; else VER="${MDTX_VER:-}"; fi
    now="$(date +%s)"
    if [ "${MDTX_TS:-0}" -le "$now" ]; then
        echo "[afk] $(date '+%F %T') ticket 已过期（$MDTX_TS <= $now），请重新登录客户端" >>"$RETRY_LOG"
        return 1
    fi
    return 0
}

run_loop() {
    local child="" rc
    trap 'if [ -n "${child:-}" ]; then kill "$child" 2>/dev/null; fi; rm -f "$LOOP_PID" "$CHILD_PID"; exit 0' INT TERM
    echo $$ >"$LOOP_PID"
    echo "[afk] loop started pid=$$ host=$HOST:$PORT keepalive=$KEEP" | tee -a "$LOOP_LOG"

    while true; do
        if ! extract_creds; then
            echo "[afk] $(date '+%F %T') 没有可用票据，停止" | tee -a "$RETRY_LOG"
            break
        fi
        echo "[afk] $(date '+%F %T') 票据 ok uid=$MDTX_UID ver=$VER 到期=$(date -d "@$MDTX_TS" '+%F %T' 2>/dev/null || echo "$MDTX_TS")" >>"$RETRY_LOG"

        ./bin/mdtx.exe -host "$HOST" -port "$PORT" \
            -uid "$MDTX_UID" -token "$MDTX_TOKEN" -ticket "$MDTX_TICKET" -ts "$MDTX_TS" -ver "$VER" \
            -keepalive "$KEEP" -ping "$PING" -once -authorized \
            -log info -logfile "logs/afk-$(date +%Y%m%d).log" \
            >"$RUN_LOG" 2>&1 &
        child=$!
        echo "$child" >"$CHILD_PID"
        echo "[afk] $(date '+%F %T') mdtx started pid=$child" >>"$RETRY_LOG"

        wait "$child"
        rc=$?
        child=""

        if grep -q "code=14" "$RUN_LOG" 2>/dev/null; then
            echo "[afk] $(date '+%F %T') 登录被拒 code=14（票据过期），停止" | tee -a "$RETRY_LOG"
            break
        fi
        if grep -q "code=102" "$RUN_LOG" 2>/dev/null; then
            echo "[afk] $(date '+%F %T') 登录被拒 code=102（版本不匹配，当前 -ver $VER），停止；请更新 MDTX_VER 或重新登录客户端" | tee -a "$RETRY_LOG"
            break
        fi
        echo "[afk] $(date '+%F %T') mdtx exited rc=$rc，30s 后重新取票重连" >>"$RETRY_LOG"
        sleep 30
    done

    rm -f "$LOOP_PID" "$CHILD_PID"
}

MODE="${1:-start}"
case "$MODE" in
    "-f"|"--foreground")
        run_loop
        ;;
    "start"|"")
        lp="$(read_pid "$LOOP_PID")"
        if pid_alive "$lp"; then
            die "已在运行（loop pid $lp）；用 'bash scripts/afk.sh stop' 停止"
        fi
        [ -x "$ROOT/bin/mdtx.exe" ] || die "找不到 bin/mdtx.exe，请先构建：go build -o bin/mdtx.exe ./cmd/mdtx"
        if ! extract_creds; then
            die "当前没有可用票据；请先登录一次客户端（日志会写入新票据）"
        fi
        echo "[afk] 票据 ok：uid=$MDTX_UID ver=$VER 到期=$(date -d "@$MDTX_TS" '+%F %T' 2>/dev/null || echo "$MDTX_TS")"
        nohup bash "$ROOT/scripts/afk.sh" --loop >"$LOOP_LOG" 2>&1 &
        echo $! >"$LOOP_PID"
        sleep 1
        echo "[afk] 已后台启动 loop pid=$(cat "$LOOP_PID")"
        echo "[afk] 查看：bash scripts/afk.sh status；停止：bash scripts/afk.sh stop"
        ;;
    "--loop")
        run_loop
        ;;
    "stop")
        stop_all
        ;;
    "status")
        show_status
        ;;
    "--dry-run")
        if ! extract_creds; then die "当前没有可用票据"; fi
        echo "[afk] 将执行："
        echo "./bin/mdtx.exe -host $HOST -port $PORT -uid '$MDTX_UID' -token '$MDTX_TOKEN' -ticket '$MDTX_TICKET' -ts $MDTX_TS -ver '$VER' -keepalive $KEEP -ping $PING -once -authorized -log info"
        ;;
    "-h"|"--help")
        sed -n '2,20p' "$0"
        ;;
    *)
        die "未知参数 $MODE；可用：start | stop | status | -f | --dry-run"
        ;;
esac
