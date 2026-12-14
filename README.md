# mysearch — 带记忆的多 provider 元搜索网关

一个 **JSON-first**、**带累积记忆**、**多 provider** 的增强版元搜索网关。
Go 单二进制部署，React 前端 `embed` 内嵌；对外暴露统一的搜索 MCP 工具 + HTTP API。

> 前身为 `searxng-mcp`（Python MCP Server v1.1.0），旧代码已归档在 [`old`](https://github.com/shennian-studio/mysearch/tree/old) 分支与 `v1.1.0-legacy` tag。本仓库是重写后的新实现。

## 核心特性

- **自建搜索库（searchlib）先行**：任何搜索先查本地搜索库（SQLite + bleve 中文倒排），命中直接返回；`fresh=true` 由调用方显式绕过搜索库直连上游
- **只积累不消亡**：不设 TTL，只记 `created_at`/`last_hit_at`/`hit_count`；`fresh=true` 由调用方显式绕过缓存
- **记忆层沉淀**：外网搜索结果按 `cacheFill` 策略沉淀进搜索库；搜索库自身查询结果绝不回写（无自循环）
- **可信度评分**：结果多/多引擎命中/有 answer → 初始可信度高；同 query 重复搜索直接命中
- **多 provider 注册表**：供应商 = 模板（能力定义）+ 实例（凭证/出口），沿用 myrelay 设计
- **代理池**：命名代理池，实例引用；round-robin + 冷却熔断（复用 mycast httptool 思路）
- **Moli 真浏览器专区**：9 个浏览器类源（百度/Bing/SearXNG/360/搜狗/头条/神马/夸克/Marginalia），CLI 一次性进程跑完即退；前端按 `kind=moli` 单开专区
- **按需抓正文（webfetch）**：`moli` 真浏览器渲染 + 提取主文本，**只返回不存储**；正文不进搜索库、不写盘
- **SearXNG 聚合表**：默认从 searx.space 官方注册表拉实例（当前 63 个），**逐站标注推荐访问方式**（`ech+moli` / `mihomo` / `direct`）并自动选出口；支持单站真探测试
- **ECH 出口节点**：配套独立项目 [echproxy](https://github.com/chentianxiong123/echproxy)，DoH 解析真实 IP + ECH 加密 SNI + uTLS 浏览器指纹，绕 DNS 污染与 SNI 阻断
- **SearXNG 作为上游**：不 fork、不继承 AGPL 代码，仅调用其公开接口/页面
- **MCP Streamable HTTP**：一个供应商 = 一个 MCP 工具 + `get_tool_schema` 渐进式发现 + `knowledge_search` 本地库工具
- **单部署**：React 前端编译产物由 Go `go:embed` 内嵌，一个二进制搞定

## 快速开始

```bash
# 一键构建（前端 + 后端，前端产物自动 embed 进二进制）
make build

# 运行（首次会自动写默认 config.json + data/mysearch.db）
./mysearch                      # 默认 0.0.0.0:8788
./mysearch -config /path/to/config.json

# 开发与检查
make test        # 单元测试
make check       # fmt-check + vet + test
```

**完整部署（systemd / Docker / 实例配置）见 [`docs/部署指南.md`](docs/部署指南.md)。**

配套组件（非本仓库，但浏览器类搜索源需要）：

| 组件 | 仓库 | 作用 |
|------|------|------|
| moli | [lexmount/moli](https://github.com/lexmount/moli) | 真无头浏览器（跑 JS/PoW），CLI 一次性进程 |
| echproxy | [chentianxiong123/echproxy](https://github.com/chentianxiong123/echproxy) | ECH 出口节点（DoH 解析 + ECH 加密 SNI + 浏览器指纹） |

## 配置（`config.json`）

沿用 myrelay 模板/实例模型：

```json
{
  "bind": "0.0.0.0", "port": 8788, "default": "duckduckgo",
  "strategy": "round-robin", "cooldownMs": 30000,
  "templates": {
    "bing": { "name": "bing", "type": "bing", "enabled": true, "noAuth": true }
  },
  "instances": [
    { "id": "bing-1", "template": "bing", "name": "Bing", "enabled": true, "proxyPool": "" }
  ],
  "proxyPools": {},
  "memory": { "dbPath": "data/mysearch.db", "confidenceMin": 80, "maxResults": 10, "scoreThreshold": 60 }
}
```

- `templates[*].type`（21 个）：
  - **抓取源（自己发 HTTP）**：`duckduckgo` / `bing` / `searxng` / `local`
  - **无头浏览器源（moli 专区，kind=`moli`）**：`baidu-moli` / `bing-moli` / `searxng-moli` / `so360-moli` / `sogou-moli` / `toutiao-moli` / `shenma-moli` / `quark-moli` / `marginalia-moli`
  - **API 源（调服务商）**：`firecrawl` / `tavily` / `exa` / `parallel` / `brave` / `serper` / `diffbot` / `google-pse`
  - 注册表见 `internal/provider/registry.go`，API 型实现见 `internal/provider/api.go`
  - SearXNG 类源默认从 **searx.space 聚合表**拉实例，按每站标注自动选出口（`ech+moli` / `mihomo` / `direct`），见 `docs/searxng公共实例清单.md`
- `instances[*].proxyPool`：引用 `proxyPools` 的 key；空 = 直连
- `memory.confidenceMin` / `scoreThreshold`：精确命中/FTS 模糊命中的可信度阈值（0-100）

## API

| 端点 | 方法 | 说明 |
|---|---|---|
| `POST /api/search` | POST | `{query, provider?, max_results?, fresh?}` → `Outcome` |
| `POST /api/webfetch` | POST | `{url, wait_ms?}` → `{title, text, html_len, text_len}`（只抓不存） |
| `GET /api/knowledge?q=...` | GET | 只查本地知识库（倒排检索） |
| `GET /api/status` | GET | 网关健康/模板/实例数 |
| `GET /api/config` | GET | 运行时配置快照 |
| `GET /api/moli/status` | GET | moli 可执行检测 + 版本 + 运行中进程内存 |
| `GET /api/searxng/instances` | GET | SearXNG 聚合实例表（含每站推荐访问方式标注） |
| `POST /api/searxng/test` | POST | `{url, mode, query?}` → 单站连通性真探（mode: direct / mihomo / ech+moli） |
| `GET /api/monitor/overview` | GET | 请求计数/成功率/状态块 |
| `GET /api/logs` | GET | JSONL 搜索日志 |
| `GET /api/service/status` | GET | 进程状态（pid/uptime/版本/路径） |
| `POST /mcp` | POST | MCP JSON-RPC（initialize / tools/list / tools/call） |

`Outcome` 字段：`results[]`（title/url/display_url/snippet/position/engine…）、`answer`、`provider`、`from_cache`、`confidence`。

## MCP 工具

- `search_all` — 通用搜索（搜索库先行 → 所有启用 provider）
- `search_<provider>` — 指定供应商搜索（11 个：`bing`/`duckduckgo`/`searxng`/`firecrawl`/`tavily`/`exa`/`parallel`/`brave`/`serper`/`diffbot`/`google-pse`）
- `knowledge_search` — 本地知识库检索（不访问上游）
- `webfetch` — 抓取指定 URL 正文（moli 渲染 + 提取，**只返回不存储**）

MCP 客户端配置：
```json
{ "mcpServers": { "mysearch": { "url": "http://<host>:8788/mcp" } } }
```

## 数据结构

两层，职责不同：

- **搜索库 `search_lib`**（自建，检索层）：`content_hash` 唯一 + title/snippet/display_url/
  position/score/published_at/favicon_url + `metadata.*` + `citation.*`（9router 命名风格），
  配 bleve 中文倒排索引（cjk 分词），SQLite LIKE 兜底。**搜索的第一层缓存**，命中即返回。
  只存轻量 snippet，**不存全文**（全文抓取另行处理）。
- **记忆表 `memory`**（沉淀层）：semantic_key 唯一、query、query_cjk、provider、
  understanding 综合产物、raw_payload 供应商特化原始响应、confidence、created_at、last_hit_at、
  hit_count + FTS5 虚拟表 `memory_fts`（中文按单字切分，零向量、零嵌入）。
  外网搜索时写入；查询侧经 `local` 模板或 `/api/knowledge` 读取，**不参与搜索首层判定**。

## 设计边界

- **不** fork SearXNG（AGPL-3.0）：只通过 JSON API 接入
- **不**用向量/嵌入：纯倒排索引（bun:sqlite 思路移植到 Go modernc sqlite）
- **不**设 TTL：知识只积累；新鲜度由调用方 `fresh=true` 控制
- 浏览器（Moli）作为独立 provider 后续通过 CDP 接入，不与网关同进程

## 原材料与致谢

- 代理池/供应商/MCP：照搬 `myrelay` 设计
- 搜索内核/HTTP 指纹：复用 `mycast` 的 `internal/search` + `internal/httptool`
- 旧版归档：`old` 分支 / `v1.1.0-legacy` tag

## License

当前**未指定开源许可证**（私有自用项目）。如需分发或二次使用，请先与作者确认授权。
