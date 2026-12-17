# mysearch-cli 命令速查

面向 AI Agent 的统一 CLI。默认输出 JSON（单行），加 `--pretty` 输出缩进。

```
mysearch-cli [--base-url URL] [--token TOKEN] [--pretty] [--timeout SEC] <command> [args]
```

- `--base-url`：服务地址，默认 `http://127.0.0.1:8788`（或环境变量 `MYSEARCH_URL`）
- `--token`：Bearer 令牌（环境变量 `MYSEARCH_TOKEN`）——服务端启用鉴权时必填
- `--timeout`：单次请求超时秒数，默认 120
- 退出码：`0` 成功 / `1` 运行错误（服务不可达、HTTP 错误）/ `2` 用法错误

## 命令

| 命令 | 作用 |
|---|---|
| `search <query> [--provider N] [--max N] [--fresh]` | 搜索（搜索库优先，未命中走上游） |
| `knowledge <query> [--max N]` | 本地知识库检索（不联网） |
| `fetch <url> [--chars N]` | 抓 URL 正文（moli 渲染，只返回不存储） |
| `lib search <query> [--max N]` | 搜索库查询 |
| `lib stats` | 搜索库监控（条目数/命中） |
| `lib dedup` | 按 content_hash 去重 |
| `lib delete --hash H` | 删一条 |
| `lib import --file f.json` | 批量导入 |
| `lib index-stats` | 倒排索引统计 |
| `lib journal-mode` | SQLite journal 模式 |
| `health` | 存活探针 |
| `status` | 进程/版本/配置路径/库路径 |
| `service reload\|restart\|status` | 服务控制 |
| `moli status\|start\|stop\|restart\|enforce` | 浏览器管理 |
| `moli instances` | SearXNG 聚合实例表 |
| `moli test --url U --mode direct\|mihomo\|ech` | 单站连通性真探 |
| `monitor overview\|providers\|blocks\|lib\|memory\|processes` | 监控数据 |
| `logs [--tail N]` | JSONL 搜索日志 |
| `config [snapshot]` | 完整设置 / 运行时快照 |
| `templates` | 模板清单 |
| `proxy preview\|import\|test` | 代理池操作 |
| `mcp-tools` | 列出 MCP 工具 |
| `mcp <tool> [--arg:key=value] [--arg-json:key=<json>]` | 调用 MCP 工具 |

## 鉴权

服务端配置了 `token` 时，所有 `/api/*` 与 `/mcp` 都需要令牌：

```bash
export MYSEARCH_TOKEN=your-token        # 推荐
mysearch-cli search "golang"            # 自动带上
mysearch-cli --token other search "x"   # 临时指定

mysearch-cli health
# → {"alive":true,"auth_ok":true,...}    auth_ok=false 说明令牌错/缺失
```

**注意**：`health` 同时做两件事——`/healthz` 存活探针（豁免鉴权，任何人可探活）
与 `/api/status` 鉴权自检（受保护）。所以 `auth_ok` 才是令牌是否正确的判据。

## 限流

服务端默认启用限流（每客户端 120 次/分、webfetch 10 次/分、全局并发搜索 8 /
webfetch 2）。触发时返回 **429** + `Retry-After` 头：

```json
{"error": "rate limit exceeded", "retry_after": 3}
```

CLI 遇 429 会以退出码 1 失败并把错误打到 stderr（AI 可据此退避重试）。
webfetch 配额独立且更严 —— 每次都起一个浏览器进程。

## 错误输出

统一结构，stderr 输出：

```json
{"error": "请求 GET /healthz 失败: ... （服务是否在 http://127.0.0.1:8788 运行？）"}
{"error": "缺少查询词", "hint": "用法: mysearch-cli lib search <query>"}
```

## 典型链路（AI 自检）

```bash
mysearch-cli health                      # 1. 服务活着？
mysearch-cli monitor overview            # 2. 整体成功率如何？
mysearch-cli monitor providers           # 3. 哪个源在冷却？
mysearch-cli search "关键词" --provider X # 4. 单源验证
mysearch-cli logs --tail 30              # 5. 看日志
```

## 与 HTTP API 对照

CLI 是 HTTP API 的薄封装，能力一一对应（32 端点全覆盖）：

| CLI | HTTP |
|---|---|
| `search` | `POST /api/search` |
| `knowledge` | `GET /api/knowledge` |
| `fetch` | `POST /api/webfetch` |
| `lib search` | `GET /api/lib` |
| `lib stats` | `GET /api/monitor/lib` |
| `lib dedup` | `POST /api/lib/dedup` |
| `lib delete` | `DELETE /api/lib` |
| `lib import` | `POST /api/lib/import-items` |
| `lib index-stats` | `GET /api/lib/index-stats` |
| `lib journal-mode` | `GET /api/lib/journal-mode` |
| `health` | `GET /healthz` |
| `status` | `GET /api/service/status` |
| `service reload/restart` | `POST /api/service/{reload,restart}` |
| `moli status` | `GET /api/moli/status` |
| `moli start/stop/restart` | `POST /api/moli/control?action=` |
| `moli enforce` | `POST /api/moli/enforce` |
| `moli instances` | `GET /api/searxng/instances` |
| `moli test` | `POST /api/searxng/test` |
| `monitor *` | `GET /api/monitor/*` |
| `monitor processes` | `GET /api/memory/processes` |
| `logs` | `GET /api/logs` |
| `config` | `GET /api/settings` |
| `config snapshot` | `GET /api/config` |
| `templates` | `GET /api/templates` |
| `proxy preview/import` | `POST /api/proxy/mihomo/{preview,import}` |
| `proxy test` | `POST /api/proxy/test` |
| `mcp-tools` / `mcp` | `POST /mcp`（tools/list / tools/call） |
