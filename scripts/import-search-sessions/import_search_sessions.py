#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""把 agent 会话日志里的 MCP / 工具「搜索结果」提炼入库（mysearch search_lib）。

扫描 DSH 风格的 session.v4.jsonl.zstd 文件，抽取搜索类工具调用，恢复每个
callId 的完整（未截断）结果，解析为条目，按 content_hash 去重后 POST 到
/api/lib/import。

用法
----
  python3 import_search_sessions.py \
      --sessions /path/to/.dsh/sessions \
      --source-type dsh-session \
      [--api http://127.0.0.1:8788] [--db /path/to/search_lib.db] \
      [--dry-run] [--include-web-fetch]

从远端取会话（例如 Android 设备 / Windows 分区）：
  ssh <host> 'cd <sessroot> && tar -cf - .' | tar -xf - -C /tmp/pull-sessions
  python3 import_search_sessions.py --sessions /tmp/pull-sessions --source-type redmi-dsh-session

提炼出来的关键知识（都是踩坑来的）
----------------------------------
1. DSH 的 session.v4.jsonl.zstd 是**多帧 zstd**。
   `ZstdDecompressor.decompress()` 只读第一帧（那个 160~260 字节的 session 头），
   会漏掉全部事件。必须用 `stream_reader` 读完整条流：

       d = zstandard.ZstdDecompressor()
       with open(p, 'rb') as fh: data = d.stream_reader(fh).read()

2. DSH 会对超长工具结果做 middle pruning，同一 callId 在会话里存**两版**：
   早期完整版 + 后期被剪的版本（正文中间是 `[... tool result middle pruned ...]`）。
   取「最长且不含 pruning 标记」的那版，即可在本地还原完整结果，不必重搜。

3. 搜索类工具 ≠ 抓网页工具。tavily_search / parallel web_search /
   exa web_search_exa 返回的是「结果集」（title/url/snippet），入库；
   web_fetch / web_fetch_exa 返回的是「网页正文」，不入库。

4. 各 provider 的结果形态不同：
   - tavily / parallel：JSON，`{"results":[{"title","url","snippet"|"content",...}]}`
   - exa：markdown 文本，按 `Title: X\\nURL: ...\\nHighlights:\\n<正文>` 分块
     exa 遇到限流会返回一段无 `Title:` 块的错误文本，解析自然得 0 条（自动跳过）。

5. 导入契约：content_hash 在 Insert 里**不去重**（纯 INSERT，UNIQUE 约束会报错）。
   所以必须自己算 content_hash 预去重；算式和 Go 侧
   `searchlib.ContentHash(title,url,snippet)` 一致：
   sha256( trim(title) + "|" + trim(url) + "|" + trim(snippet) )
"""

from __future__ import annotations

import argparse
import glob
import hashlib
import json
import os
import re
import sqlite3
import sys
import urllib.error
import urllib.request
from collections import OrderedDict
from collections import Counter

try:
    import zstandard
except ImportError:  # 仅 --dry-run 之外才需要
    zstandard = None

PRUNE_MARKER = "tool result middle pruned"
SNIPPET_MAX = 4000  # 与 Go 侧导入一致
PROVIDER_MAP = {"tavily": "mcp-tavily", "parallel": "mcp-parallel", "exa": "mcp-exa"}

# 命中即视为「搜索类」调用（工具名子串匹配）
SEARCH_TOOLS = ("tavily_search", "web_search", "web_search_exa")
# 命中即排除的「抓网页类」调用
FETCH_TOOLS = ("web_fetch",)
# 这些 args 字段里带查询词（按优先级取第一个非空）
QUERY_KEYS = ("query", "objective", "search_queries", "input")


# --------------------------------------------------------------------------- 读取会话

def read_session(path: str) -> str:
    """读一个 session.v4.jsonl.zstd。多帧 zstd，必须用 stream_reader。"""
    if zstandard is None:
        raise SystemExit("需要 zstandard：pip3 install zstandard")
    dec = zstandard.ZstdDecompressor()
    with open(path, "rb") as fh:
        return dec.stream_reader(fh).read().decode("utf-8", errors="replace")


def _text_of(message: dict) -> str:
    """tool/result 的 message.content 可能是 str 或 [{type,text}]。"""
    c = message.get("content")
    if isinstance(c, list):
        return "".join(x.get("text", "") for x in c if isinstance(x, dict))
    return c or ""


def extract_calls(text: str) -> dict:
    """解析 JSONL 事件，返回 {callId: call}（取每个 callId 的完整结果版）。"""
    calls: dict = {}
    results: dict = {}
    for line in text.split("\n"):
        if not line.strip():
            continue
        try:
            e = json.loads(line)
        except Exception:
            continue
        t = e.get("type")
        if t == "tool/call":
            d = e.get("data") or {}
            name = d.get("name") or ""
            cid = d.get("callId")
            if name and cid:
                calls[cid] = {"name": name, "args": d.get("arguments", "")}
        elif t == "tool/result":
            msg = (e.get("data") or {}).get("message") or {}
            cid = msg.get("toolCallId")
            if not isinstance(cid, str) or not cid:
                continue
            cur = {"text": _text_of(msg), "isError": bool(msg.get("isError"))}
            prev = results.get(cid)

            def better(a: dict, b: dict) -> bool:
                # 未剪版优先，其次更长者
                sa = (0 if PRUNE_MARKER in a["text"] else 1, len(a["text"]))
                sb = (0 if PRUNE_MARKER in b["text"] else 1, len(b["text"]))
                return sa > sb

            if prev is None or better(cur, prev):
                results[cid] = cur

    out = {}
    for cid, c in calls.items():
        r = results.get(cid)
        if r is None:
            continue
        out[cid] = {**c, "result_text": r["text"], "isError": r["isError"]}
    return out


# --------------------------------------------------------------------------- 解析条目

def get_arg(args: str, key: str) -> str:
    try:
        a = json.loads(args)
    except Exception:
        return ""
    if not isinstance(a, dict):
        return ""
    for k in ([key] if key else QUERY_KEYS):
        v = a.get(k)
        if v:
            return v if isinstance(v, str) else " ".join(map(str, v))
    return ""


def parse_json_results(result_text: str, provider: str, query: str) -> list:
    """tavily / parallel 的 JSON 结果集。

    摘要字段各 provider 不同：tavily 用 `snippet`，parallel 用 `excerpts`
    （字符串**列表**，需拼接），个别用 `content` / `description`。
    """
    try:
        r = json.loads(result_text)
    except Exception:
        return []
    res = r.get("results") if isinstance(r, dict) else None
    if not isinstance(res, list):
        return []
    items = []
    for i, x in enumerate(res):
        if not isinstance(x, dict):
            continue
        title = (x.get("title") or x.get("name") or "").strip()
        url = x.get("url")
        snippet = x.get("snippet") or x.get("content") or x.get("description") or ""
        if not snippet:  # parallel 的结果摘要在 excerpts 列表里
            ex = x.get("excerpts")
            if isinstance(ex, list):
                snippet = "\n".join(str(e) for e in ex if e)
            elif isinstance(ex, str):
                snippet = ex
        if not title or not url:
            continue
        items.append({
            "query": query, "provider": provider, "title": title,
            "url": url, "snippet": snippet.strip()[:SNIPPET_MAX], "position": i + 1,
        })
    return items


_EXA_BLOCK = re.compile(r"Title: (.*?)\nURL: (\S+)")


def parse_exa_text(result_text: str, query: str) -> list:
    """exa：markdown 块（Title:/URL:/Highlights:）。限流错误文本无 Title:，得 0 条。"""
    items = []
    n = 0
    for block in re.split(r"\n(?=Title: )", result_text):
        m = _EXA_BLOCK.match(block)
        if not m:
            continue
        title, url = m.group(1).strip(), m.group(2)
        hl = block.split("Highlights:", 1)
        snippet = (hl[1] if len(hl) > 1 else "").strip()[:SNIPPET_MAX]
        if not title or not url:
            continue
        n += 1
        items.append({
            "query": query, "provider": "exa", "title": title,
            "url": url, "snippet": snippet, "position": n,
        })
    return items


def parse_calls(calls: dict, include_fetch: bool = False) -> list:
    """把所有调用解析成条目；默认只导入「搜索结果」，排除 web_fetch 网页正文。"""
    items = []
    for c in calls.values():
        name = c["name"]
        if any(s in name for s in SEARCH_TOOLS):
            is_search = True
        elif include_fetch and any(f in name for f in FETCH_TOOLS):
            is_search = True
        else:
            continue
        if c["isError"]:
            continue
        rt = c["result_text"]
        if PRUNE_MARKER in rt:  # 极端情况下仍被剪，说明没取到完整版
            continue
        query = get_arg(c["args"], "")  # 遍历 query/objective/search_queries/input
        if "tavily" in name:
            items += parse_json_results(rt, "tavily", query)
        elif "parallel" in name:
            items += parse_json_results(rt, "parallel", query)
        elif "exa" in name:
            items += parse_exa_text(rt, query)
    return items


# --------------------------------------------------------------------------- 导入

def content_hash(title: str, url: str, snippet: str) -> str:
    """与 Go 侧 searchlib.ContentHash 完全一致。"""
    parts = "|".join([title.strip(), url.strip(), snippet.strip()])
    return hashlib.sha256(parts.encode("utf-8")).hexdigest()


def existing_hashes(db_path: str | None) -> set:
    if not db_path or not os.path.exists(db_path):
        return set()
    con = sqlite3.connect(db_path, timeout=60)
    con.execute("PRAGMA busy_timeout=60000")
    try:
        return {h for (h,) in con.execute("select content_hash from search_lib")}
    finally:
        con.close()


def post_import(api: str, body: dict) -> None:
    req = urllib.request.Request(
        api.rstrip("/") + "/api/lib/import",
        data=json.dumps(body, ensure_ascii=False).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=30) as r:
        json.loads(r.read())


def run(args) -> int:
    if zstandard is None:
        raise SystemExit("需要 zstandard：pip3 install zstandard")

    files = sorted(glob.glob(os.path.join(args.sessions, "**", "session.v4.jsonl.zstd"),
                              recursive=True))
    if not files:
        raise SystemExit(f"未在 {args.sessions} 找到 session.v4.jsonl.zstd")
    print(f"会话文件: {len(files)} 个")

    calls: dict = {}
    for f in files:
        try:
            text = read_session(f)
        except Exception as e:
            print(f"  [跳过] {f}: {e}", file=sys.stderr)
            continue
        calls.update(extract_calls(text))
    print(f"工具调用: {len(calls)} 个")

    items = parse_calls(calls, include_fetch=args.include_web_fetch)
    by_provider = Counter(i["provider"] for i in items)
    print(f"解析出条目: {len(items)} 个  {dict(by_provider)}")

    # 标注模式：只把存量行的来源 query 补上（不新增），匹配 content_hash。
    if args.annotate:
        if not args.db:
            raise SystemExit("--annotate 需要 --db 指定 search_lib.db")
        con = sqlite3.connect(args.db, timeout=60)
        con.execute("PRAGMA busy_timeout=60000")
        updated = skipped = 0
        for it in items:
            q = (it.get("query") or "").strip()
            if not q:
                skipped += 1
                continue
            h = content_hash(it["title"], it["url"], it["snippet"])
            cur = con.execute(
                "UPDATE search_lib SET query=? WHERE content_hash=? "
                "AND (query IS NULL OR query='')", (q, h))
            updated += cur.rowcount
        # URL 兜底：hash 匹配不上的（title/snippet 已变），按 url 补来源 query。
        # 同 url 多个 query 取出现最多的。
        url_q: dict = {}
        for it in items:
            q = (it.get("query") or "").strip()
            u = (it.get("url") or "").strip()
            if not q or not u:
                continue
            c = url_q.setdefault(u, Counter())
            c[q] += 1
        url_updated = 0
        for u, c in url_q.items():
            q = c.most_common(1)[0][0]
            cur = con.execute(
                "UPDATE search_lib SET query=? WHERE url=? "
                "AND (query IS NULL OR query='')", (q, u))
            url_updated += cur.rowcount
        con.commit()
        con.close()
        print(f"标注存量 query: 更新 {updated} 行(hash) + {url_updated} 行(url), "
              f"无 query 跳过 {skipped} 条")
        return 0

    if args.dump:
        with open(args.dump, "w", encoding="utf-8") as fh:
            json.dump(items, fh, ensure_ascii=False)
        print(f"已写出中间条目 -> {args.dump}")

    # 去重
    seen: set = set()
    fresh = []
    for it in items:
        h = content_hash(it["title"], it["url"], it["snippet"])
        it["h"] = h
        if h in seen or h in args.hashes:
            continue
        seen.add(h)
        fresh.append(it)
    print(f"去重后新增: {len(fresh)} 个（跳过 {len(items) - len(fresh)}）")

    if args.dry_run:
        print("[dry-run] 不导入")
        return 0

    # 按 (query, provider) 分组导入
    groups: "OrderedDict" = OrderedDict()
    for it in fresh:
        groups.setdefault((it["query"] or "", it["provider"]), []).append(it)
    print(f"分批导入: {len(groups)} 个 (query, provider) 组")

    added = failed = 0
    for (q, p), g in groups.items():
        body = {
            "query": q or "(无查询)",
            "provider": args.provider_prefix + p,
            "results": [{"title": x["title"], "url": x["url"], "snippet": x["snippet"],
                          "position": x["position"], "source_type": args.source_type}
                         for x in g],
        }
        try:
            post_import(args.api, body)
            added += len(g)
        except (urllib.error.URLError, urllib.error.HTTPError) as e:
            failed += len(g)
            if failed <= 5:
                print(f"  [失败] {q[:40]!r} {p}: {e}", file=sys.stderr)
    print(f"导入完成: 新增 {added} 条, 失败 {failed} 条")
    if added:
        print(f"下一步重建索引: POST {args.api.rstrip('/')}/api/lib/index-rebuild")
    return 0 if failed == 0 else 1


def main() -> int:
    ap = argparse.ArgumentParser(
        description="从 agent 会话日志提炼搜索结果并导入 mysearch search_lib。")
    ap.add_argument("--sessions", required=True,
                    help="会话根目录（递归查找 session.v4.jsonl.zstd）")
    ap.add_argument("--source-type", default="dsh-session",
                    help="导入后落到 meta_source_type 的来源标记，如 dsh-session / "
                         "redmi-dsh-session / win-dsh-session（默认 dsh-session）")
    ap.add_argument("--api", default="http://127.0.0.1:8788", help="mysearch 服务地址")
    ap.add_argument("--db", default=None,
                    help="search_lib.db 路径，用于预去重；缺省不去重（靠 UNIQUE 约束）")
    ap.add_argument("--provider-prefix", default="mcp-",
                    help="cite_provider 前缀，使 mcp-tavily/mcp-parallel/mcp-exa 与既有数据统一")
    ap.add_argument("--include-web-fetch", action="store_true",
                    help="连 web_fetch 的网页正文一起导入（默认排除）")
    ap.add_argument("--dump", default=None, help="把中间条目 JSON 写到该路径，便于人工核对")
    ap.add_argument("--dry-run", action="store_true", help="只统计不导入")
    ap.add_argument("--annotate", action="store_true",
                    help="只标注存量行的来源 query（UPDATE 匹配行，不新增）；需 --db")
    args = ap.parse_args()
    args.hashes = existing_hashes(args.db) if args.db else set()
    if args.hashes:
        print(f"已有 content_hash: {len(args.hashes)} 个（来自 {args.db}）")
    return run(args)


if __name__ == "__main__":
    sys.exit(main())