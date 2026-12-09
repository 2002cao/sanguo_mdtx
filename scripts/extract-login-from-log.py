#!/usr/bin/env python3
"""从《三国：谋定天下》(NSLG) 客户端日志中提取登录凭证。

免抓包原理：客户端每次登录都会在 LocalPersistentData/logs_1_*.txt 里明文打印：

  [Account] account_bilibili_login <uid> <access_key> ... 1008 ...
  [Account] account_bilibili_loginResponse code 0
  OnDefPropertiesChanged account_name BL_<uid>
  OnDefPropertiesChanged token <base64 ticket>
  OnDefPropertiesChanged timestamp <unix 过期时间>
  Account:white_list_check <token> BL_<uid> <avatarId>

本脚本取「最新日志里最后一次成功登录」，输出 mdtx 需要的
-uid / -token / -ticket / -ts。

示例：
  # 打印可直接 eval 的变量
  eval "$(python scripts/extract-login-from-log.py)"
  ./bin/mdtx.exe -host 47.101.186.175 -port 20010 \\
      -uid "$MDTX_UID" -token "$MDTX_TOKEN" -ticket "$MDTX_TICKET" -ts "$MDTX_TS" ...

  # 直接打印一条完整命令
  python scripts/extract-login-from-log.py --command --keepalive 24h

  # 指定日志文件/目录
  python scripts/extract-login-from-log.py --log "...\\logs_1_xxx.txt"
  python scripts/extract-login-from-log.py --dir "D:\\bilibili Game\\NSLG\\NSLG Game\\LocalPersistentData"

注意：日志里含账号凭证，勿提交到版本库或外发。
"""
from __future__ import annotations

import argparse
import base64
import glob
import json
import os
import re
import sys
import time

DEFAULT_LOG_DIR = r"D:\bilibili Game\NSLG\NSLG Game\LocalPersistentData"
DEFAULT_HOST = "47.101.186.175"
DEFAULT_PORT = 20010
# 兜底版本号：日志/补丁日志都取不到时使用。也可用环境变量 NSLG_VER 覆盖。
DEFAULT_VERSION = "1.39.2"

LOGIN_OK = "account_bilibili_loginResponse code 0"

RE_ACCESS = re.compile(r"account_bilibili_login (\d+) (\S+) \d+ (?:true|false)")
RE_TOKEN = re.compile(r"white_list_check ([0-9A-Fa-f]{32}) (BL_\w+)")
RE_TICKET = re.compile(r"OnDefPropertiesChanged token (\S+)")
RE_TS = re.compile(r"OnDefPropertiesChanged timestamp (\d+)")
RE_PATCH = re.compile(r"Restart patch begin[^\r\n]*")
# 兜底：某些日志截断/未打出 Restart patch，但会有这行，bundle 版本同样在 @ 前。
RE_CLIENT_VER = re.compile(r"Client version is [^\r\n]*")
RE_SEMVER_AT = re.compile(r"(\d+\.\d+\.\d+)@[0-9a-f]+")
RE_PATCH_LOG = "patch_log_1.txt"


class ExtractError(Exception):
    pass


def candidate_logs(directory: str, limit: int = 10) -> list[str]:
    patterns = [os.path.join(directory, "logs_1_*.txt"), os.path.join(directory, "logs_*.txt")]
    files: list[str] = []
    for pat in patterns:
        files.extend(glob.glob(pat))
    files = sorted(set(files), key=lambda f: os.path.getmtime(f), reverse=True)
    return files[:limit]


def read_text(path: str) -> str:
    with open(path, "rb") as fh:
        raw = fh.read()
    # 客户端日志为 UTF-8；个别环境可能是 GBK，做一次兜底。
    try:
        return raw.decode("utf-8")
    except UnicodeDecodeError:
        return raw.decode("gbk", errors="replace")


def last_match(pattern: re.Pattern[str], text: str) -> re.Match[str] | None:
    m = None
    for m in pattern.finditer(text):
        pass
    return m


def valid_ticket(ticket: str) -> bool:
    """ticket 应为 base64，解码后是 32 字节的十六进制字符串。"""
    try:
        raw = base64.b64decode(ticket, validate=True)
    except Exception:
        return False
    return len(raw) == 32 and all(c in b"0123456789abcdefABCDEF" for c in raw)


def bundle_versions(text: str) -> list[str]:
    """从一段日志里找出 bundle 版本号（按出现顺序）。"""
    out: list[str] = []
    for pattern in (RE_PATCH, RE_CLIENT_VER):
        for line in pattern.finditer(text):
            out.extend(RE_SEMVER_AT.findall(line.group()))
    return out


def detect_version(paths: list[str], log_dir: str | None = None) -> tuple[str | None, str | None]:
    """从「最新」的日志来源确定当前 bundle 版本，返回 (version, source)。

    版本号与凭证解耦：凭证可能取自旧日志（新日志还没登录），但版本必须是最新的，
    否则服务端回 code=102。按文件 mtime 从新到旧找第一个带版本的来源：
      1. 候选日志 + 同目录 patch_log_1.txt（补丁下载日志）
      2. 环境变量 NSLG_VER
      3. 内置 DEFAULT_VERSION
    """
    sources = [p for p in paths if os.path.isfile(p)]
    if log_dir:
        plog = os.path.join(log_dir, RE_PATCH_LOG)
        if os.path.isfile(plog) and plog not in sources:
            sources.append(plog)
    sources.sort(key=lambda f: os.path.getmtime(f), reverse=True)
    for path in sources:
        vers = bundle_versions(read_text(path))
        if vers:
            return vers[-1], path
    env = os.environ.get("NSLG_VER", "").strip()
    if env:
        return env, "env:NSLG_VER"
    return DEFAULT_VERSION, "builtin-default"


def extract(path: str) -> dict[str, str | int]:
    text = read_text(path)
    idx = text.rfind(LOGIN_OK)
    if idx < 0:
        raise ExtractError(f"no successful login marker in {path}")

    # 登录成功之后的内容：token 属性、timestamp、white_list_check
    block = text[idx:]
    tok = last_match(RE_TOKEN, block) or last_match(RE_TOKEN, text)
    tkt = last_match(RE_TICKET, block) or last_match(RE_TICKET, text)
    ts = last_match(RE_TS, block) or last_match(RE_TS, text)
    # access_key 在成功标记之前那一行，回看一小段
    acc = last_match(RE_ACCESS, text[max(0, idx - 8192): idx + len(LOGIN_OK)])

    missing = [name for name, m in (("token/uid", tok), ("ticket", tkt), ("timestamp", ts)) if m is None]
    if missing:
        raise ExtractError(f"failed to parse {', '.join(missing)} from {path}")

    uid = tok.group(2)
    token = tok.group(1)
    ticket = tkt.group(1)
    stamp = int(ts.group(1))

    # 登录请求的 version 字段要跟当前 bundle 版本一致，否则服务端回 code=102。
    # 日志形如：Restart patch begin Windows-Release 1.39.0@xxx 1.0.0@xxx 1.39.2@xxx
    # 若本文件取不到（日志截断、更新后未打出），留空，由 main() 走兜底链。
    vers = bundle_versions(text)
    version = vers[-1] if vers else ""

    if not valid_ticket(ticket):
        print(f"warning: unexpected ticket format (want base64(32 hex)): {ticket}", file=sys.stderr)

    return {
        "log": path,
        "uid": uid,
        "token": token,
        "ticket": ticket,
        "timestamp": stamp,
        "expires_at": time.strftime("%Y-%m-%d %H:%M:%S", time.localtime(stamp)),
        "version": version,
        "access_key": acc.group(2) if acc else "",
    }


def emit_env(r: dict) -> None:
    print(f"export MDTX_UID={sh(r['uid'])}")
    print(f"export MDTX_TOKEN={sh(r['token'])}")
    print(f"export MDTX_TICKET={sh(r['ticket'])}")
    print(f"export MDTX_TS={r['timestamp']}")
    if r.get("version"):
        print(f"export MDTX_VER={sh(r['version'])}")


def emit_args(r: dict) -> None:
    out = f"-uid {sh(r['uid'])} -token {sh(r['token'])} -ticket {sh(r['ticket'])} -ts {r['timestamp']}"
    if r.get("version"):
        out += f" -ver {sh(r['version'])}"
    print(out)


def sh(v: object) -> str:
    s = str(v)
    return "'" + s.replace("'", "'\\''") + "'"


def emit_command(r: dict, args: argparse.Namespace) -> None:
    logfile = args.logfile or time.strftime("logs/afk-%Y%m%d.log")
    ver = args.ver or r.get("version") or DEFAULT_VERSION
    print(
        "./bin/mdtx.exe -host {host} -port {port} "
        "-uid {uid} -token {token} -ticket {ticket} -ts {ts} -ver {ver} "
        "-keepalive {keep} -ping 3s -once -authorized -log info -logfile {logfile}".format(
            host=args.host,
            port=args.port,
            uid=sh(r["uid"]),
            token=sh(r["token"]),
            ticket=sh(r["ticket"]),
            ts=r["timestamp"],
            ver=sh(ver),
            keep=args.keepalive,
            logfile=sh(logfile),
        )
    )


def main() -> int:
    ap = argparse.ArgumentParser(description="从 NSLG 客户端日志提取登录凭证（免抓包）")
    ap.add_argument("--log", help="指定 logs_1_*.txt 文件")
    ap.add_argument("--dir", default=os.environ.get("NSLG_LOG_DIR", DEFAULT_LOG_DIR),
                    help=f"日志目录（默认 {DEFAULT_LOG_DIR}）")
    ap.add_argument("--format", choices=["env", "args", "json"], default="env",
                    help="输出格式：env（默认，可 eval）/ args / json")
    ap.add_argument("--command", action="store_true", help="打印完整 mdtx 命令（不解析 --format）")
    ap.add_argument("--host", default=DEFAULT_HOST, help=f"--command 用目标地址（默认 {DEFAULT_HOST}）")
    ap.add_argument("--port", type=int, default=DEFAULT_PORT, help=f"--command 用端口（默认 {DEFAULT_PORT}）")
    ap.add_argument("--keepalive", default="24h", help="--command 的 -keepalive（默认 24h）")
    ap.add_argument("--ver", help="强制指定客户端版本，覆盖自动提取与兜底")
    ap.add_argument("--logfile", help="--command 的 -logfile（默认 logs/afk-<日期>.log）")
    ap.add_argument("--allow-expired", action="store_true", help="ticket 已过期时仍以 0 退出")
    args = ap.parse_args()

    if args.log:
        candidates = [args.log]
    else:
        candidates = candidate_logs(args.dir)
        if not candidates:
            raise SystemExit(f"error: no logs_1_*.txt under {args.dir}")

    r = None
    errs: list[str] = []
    for path in candidates:
        if not os.path.isfile(path):
            errs.append(f"not found: {path}")
            continue
        try:
            r = extract(path)
            break
        except ExtractError as e:
            errs.append(str(e))
    if r is None:
        raise SystemExit("error: no log with a successful login found:\n  " + "\n  ".join(errs[:5]))

    print(f"log: {r['log']}", file=sys.stderr)
    print(f"account: {r['uid']}  ticket expires: {r['expires_at']}", file=sys.stderr)

    # 版本兜底：版本号必须取「最新」来源（可能与凭证来自不同、更新的日志），
    # 更新后客户端还没重新登录时，凭证在旧日志、版本在新日志/patch_log。
    if args.ver:
        ver, src = args.ver, "cli:--ver"
    else:
        log_dir = os.path.dirname(args.log) if args.log else args.dir
        ver, src = detect_version(candidates, log_dir)
        if r.get("version") and ver and r["version"] != ver:
            print(f"warning: version mismatch, using {ver} from {src} "
                  f"(login log had {r['version']})", file=sys.stderr)
        ver = ver or r.get("version") or DEFAULT_VERSION
    r["version"] = ver
    r["version_source"] = src
    print(f"version: {ver} ({src})", file=sys.stderr)

    expired = int(r["timestamp"]) <= int(time.time())
    if expired:
        print("warning: ticket already expired; log in with the game client again.", file=sys.stderr)
        if not args.allow_expired:
            return 2

    if args.command:
        emit_command(r, args)
    elif args.format == "json":
        print(json.dumps(r, ensure_ascii=False, indent=2))
    elif args.format == "args":
        emit_args(r)
    else:
        emit_env(r)
    return 0


if __name__ == "__main__":
    sys.exit(main())
