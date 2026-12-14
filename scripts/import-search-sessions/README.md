# import-search-sessions

从 **agent 会话日志**里提炼「搜索结果」并导入 mysearch 的 `search_lib`。

把散落在各个 agent 的 session 日志（DSH / 远端 DSH / Windows 分区 DSH 等）里的
MCP / 工具搜索调用，还原成结构化的 `{title,url,snippet}` 条目，按 `content_hash`
去重后写进 `search_lib`（经 `/api/lib/import`）。

这是扫描导入工作的沉淀版 —— 每次从新的一台机器 / 一个分区拉 session 时，
只需跑这一个脚本，不必重写解析逻辑。

## 用法

```bash
# 依赖（一次性）
pip3 install zstandard

# 本机 DSH 会话
python3 import_search_sessions.py \
    --sessions /mnt/shared/.dsh/sessions \
    --source-type dsh-session \
    --db /mnt/shared/mysearch/search_lib.db

# 从远端（Android 设备 / Windows 分区）拉会话再导入
ssh <host> 'cd <session-root> && tar -cf - .' | tar -xf - -C /tmp/pull-sessions
python3 import_search_sessions.py \
    --sessions /tmp/pull-sessions \
    --source-type redmi-dsh-session \
    --db /mnt/shared/mysearch/search_lib.db

# 只统计不导入
python3 import_search_sessions.py --sessions <root> --dry-run
```

| 参数 | 说明 | 默认 |
|---|---|---|
| `--sessions` | 会话根目录（递归找 `session.v4.jsonl.zstd`） | 必填 |
| `--source-type` | 落到 `meta_source_type` 的来源标记 | `dsh-session` |
| `--api` | mysearch 服务地址 | `http://127.0.0.1:8788` |
| `--db` | `search_lib.db` 路径，用于预去重；不传则靠 UNIQUE 约束 | 无 |
| `--provider-prefix` | `cite_provider` 前缀 | `mcp-` |
| `--include-web-fetch` | 连 web_fetch 网页正文一起导入（一般不要） | 关闭 |
| `--dump` | 把中间条目写到该路径，便于人工核对 | 无 |
| `--dry-run` | 只统计不导入 | 关闭 |

导入完成后重建索引（脚本末尾会提示）：

```bash
curl -X POST http://127.0.0.1:8788/api/lib/index-rebuild
```

## 提炼出来的关键知识（踩坑记）

1. **DSH 的 `session.v4.jsonl.zstd` 是多帧 zstd。**
   `zstandard.ZstdDecompressor.decompress()` 只解第一帧（那个 160~260 字节的
   session 头），会把所有事件漏掉，表现为「提取 0 调用」。必须用
   `stream_reader` 读整条流：`d.stream_reader(fh).read()`。

2. **DSH 对超长工具结果做 middle pruning。**
   同一 `callId` 在会话里存两版：早期**完整版** + 后期被剪版（正文中间是
   `[... tool result middle pruned ...]`）。取「**最长且不含 pruning 标记**」的
   那版，即可在本地还原完整结果，不用重搜。

3. **搜索类工具 ≠ 抓网页工具。**
   入库的是**结果集**：`tavily_search`、`parallel web_search`、`exa web_search_exa`
   （`title/url/snippet`）。`web_fetch` / `web_fetch_exa` 返回的是**网页正文**，
   不入库（`--include-web-fetch` 才能打开，默认关闭）。

4. **各 provider 的结果形态不同**（解析器按此分派）：
   - **tavily / parallel**：JSON，`{"results":[{...}]}`。
     摘要字段不同：tavily 用 `snippet`，**parallel 用 `excerpts`（字符串列表，需拼接）**，
     个别用 `content` / `description`。漏了 `excerpts` 会解析出一堆空 snippet。
   - **exa**：markdown 文本，按 `Title: X\nURL: ...\nHighlights:\n<正文>` 分块。
     遇到限流会返回一段无 `Title:` 的报错文本，解析自然得 0 条（自动跳过）。

5. **`content_hash` 在 Insert 里不去重**（纯 INSERT，UNIQUE 约束会报错）。
   所以脚本自己算 `content_hash` 预去重，算式与 Go 侧
   `searchlib.ContentHash(title,url,snippet)` 完全一致：
   `sha256( trim(title) + "|" + trim(url) + "|" + trim(snippet) )`。
   算式不一致会导致「同一条结果被当成新增」而堆重复。

## 校验：脚本可复现

对同一批会话重跑，`--dry-run` 应显示「去重后新增 0」。
如果显示有新增，多半是解析器取到的 `snippet` 与既有行不一致（字段名 / 截断 /
`trim` 差异），先查 `--dump` 出来的中间条目，再对齐算式。

> 其余两条独立流：**omp** 会话的搜索结果在被 `shaken` 到
> `<session>/<step>.shake.log`（artifact），**pi** 的 codemode 会把超长输出
> slice 到 6000 字符并 spill 到 `/tmp`。这两套格式与 DSH 不同，是另一次单独
> 恢复，未并入本脚本。
