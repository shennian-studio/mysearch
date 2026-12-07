# mysearch — 带记忆的多 provider 元搜索网关

一个 **JSON-first**、**带累积记忆**、**多 provider** 的增强版元搜索网关。
Go 单二进制部署，React 前端 `embed` 内嵌；对外暴露统一的搜索 MCP 工具 + HTTP API。

> 前身为 `searxng-mcp`（Python MCP Server v1.1.0），旧代码已归档在 [`old`](https://github.com/shennian-studio/mysearch/tree/old) 分支与 `v1.1.0-legacy` tag。本仓库是重写后的新实现。

## 核心特性

- **记忆层先行**：任何搜索先查本地 SQLite 记忆，高可信直接返回，不碰上游
- **只积累不消亡**：不设 TTL，只记 `created_at`/`last_hit_at`/`hit_count`；`fresh=true` 由调用方显式绕过缓存
- **可信度评分**：结果多/多引擎命中/有 answer → 初始可信度高；同 query 重复搜索直接命中
- **多 provider 注册表**：供应商 = 模板（能力定义）+ 实例（凭证/出口），沿用 myrelay 设计
- **代理池**：命名代理池，实例引用；round-robin + 冷却熔断（复用 mycast httptool 思路）
- **SearXNG 作为上游**：程序化双 feed 实例池（searx.space + 默认清单），JSON 通道；不 fork、不继承 AGPL 代码
- **MCP Streamable HTTP**：一个供应商 = 一个 MCP 工具 + `get_tool_schema` 渐进式发现 + `knowledge_search` 本地库工具
- **单部署**：React 前端编译产物由 Go `go:embed` 内嵌，一个二进制搞定

## 快速开始

```bash
# 构建前端
cd web && npm install && npm run build && cd ..

# 复制前端产物到 embed 目录（每次改前端后都要）
mkdir -p cmd/mysearch/web && cp -r web/dist cmd/mysearch/web/

# 构建后端
go build -o mysearch ./cmd/mysearch

# 运行（首次会自动写默认 config.json + data/mysearch.db）
./mysearch                      # 默认 0.0.0.0:8788
./mysearch -port 8790 -config /path/to/config.json
```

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

- `templates[*].type`（11 个，完整照搬 myrelay 搜索能力）：
  - 免 key：`duckduckgo` / `bing` / `searxng` / `firecrawl` / `tavily` / `exa` / `parallel`
  - 需 key：`brave` / `serper` / `diffbot` / `google-pse`（cx 填在实例 extra）
  - 注册表见 `internal/provider/registry.go`，API 型实现见 `internal/provider/api.go`
- `instances[*].proxyPool`：引用 `proxyPools` 的 key；空 = 直连
- `memory.confidenceMin` / `scoreThreshold`：精确命中/FTS 模糊命中的可信度阈值（0-100）

## API

| 端点 | 方法 | 说明 |
|---|---|---|
| `POST /api/search` | POST | `{query, provider?, max_results?, fresh?}` → `Outcome` |
| `GET /api/knowledge?q=...` | GET | 只查本地知识库（倒排检索） |
| `GET /api/status` | GET | 网关健康/模板/实例数 |
| `GET /api/config` | GET | 运行时配置快照 |
| `POST /mcp` | POST | MCP JSON-RPC（initialize / tools/list / tools/call） |

`Outcome` 字段：`results[]`（title/url/display_url/snippet/position/engine…）、`answer`、`provider`、`from_cache`、`confidence`。

## MCP 工具

- `search_all` — 通用搜索（记忆先行 → 所有启用 provider）
- `search_<provider>` — 指定供应商搜索（11 个：`bing`/`duckduckgo`/`searxng`/`firecrawl`/`tavily`/`exa`/`parallel`/`brave`/`serper`/`diffbot`/`google-pse`）
- `knowledge_search` — 本地知识库检索（不访问上游）

MCP 客户端配置：
```json
{ "mcpServers": { "mysearch": { "url": "http://<host>:8788/mcp" } } }
```

## 数据结构

记忆表 `memory`（semantic_key 唯一、query、query_cjk、provider、understanding 综合产物、
raw_payload 供应商特化原始响应、confidence、created_at、last_hit_at、hit_count）
+ FTS5 虚拟表 `memory_fts`（中文按单字切分，零向量、零嵌入）。

## 设计边界

- **不** fork SearXNG（AGPL-3.0）：只通过 JSON API 接入
- **不**用向量/嵌入：纯倒排索引（bun:sqlite 思路移植到 Go modernc sqlite）
- **不**设 TTL：知识只积累；新鲜度由调用方 `fresh=true` 控制
- 浏览器（Moli）作为独立 provider 后续通过 CDP 接入，不与网关同进程

## 原材料与致谢

- 代理池/供应商/MCP：照搬 `myrelay` 设计
- 搜索内核/HTTP 指纹：复用 `mycast` 的 `internal/search` + `internal/httptool`
- 旧版归档：`old` 分支 / `v1.1.0-legacy` tag
