# searxng-mcp — 增强版元搜索网关（重构中）

> 仓库原为 `shennian-studio/searxng-mcp`：一个纯 Python 的 SearXNG MCP Server。
> 旧的 v1.1.0 代码已归档，本仓库现作为**增强版元搜索网关**的新起点重新建设。

## 归档状态

| 内容 | 位置 | 说明 |
|---|---|---|
| 旧版全部代码（v1.1.0, Python） | 分支 [`old`](https://github.com/shennian-studio/searxng-mcp/tree/old) | 原始 `server.py` / Dockerfile / README，冻结不再修改 |
| 旧版不可变快照 | Tag [`v1.1.0-legacy`](https://github.com/shennian-studio/searxng-mcp/releases/tag/v1.1.0-legacy) | 指向归档提交 `074bf01`，永久保留 |
| 当前开发线 | `master` | 清空旧代码，从这里开始重构 |

旧版摘要：纯 Python 实现的 MCP 2025-03-26 Streamable HTTP 服务器，单一 `/mcp` 端点，
提供 `search_web` / `search_science` / `search_technical` / `get_engine_list` / `read_url`
五个工具，通过 `httpx` 查询外部 SearXNG 实例（默认 `http://192.168.31.82:8080`）。
无需 MCP SDK，带会话管理、限流、并发控制、Origin 校验。原件请用 `git checkout old` 或克隆后切分支查看。

## 新方向（规划）

把项目重做成一个 **JSON-first、带记忆层、多 provider 的增强版 SearXNG 元搜索网关**：

- **不是 fork SearXNG**：SearXNG 本体（AGPL-3.0）只作为数据源之一，通过 JSON API 接入；不继承其代码
- **多 provider**：SearXNG 反代 + 浏览器搜索（Moli/CDP）+ 免费/付费搜索 API，按场景选路
- **先查缓存**：任何搜索调用先查记忆层，命中直接返回，不碰 provider
- **记忆只积累不消亡**：不设 TTL，只记 `created_at` / `last_hit_at`；要新结果由调用方显式 `fresh=true` 绕过
- **存储按 provider 特化**：入口归一用于选路/去重，存储层保留各 provider 原始结构
- **纯倒排索引**：Bun 内置 `bun:sqlite` FTS5（零依赖），不引入向量/嵌入
- **语言**：TypeScript / Bun（沿用既有生态，不在手机上重起 Python 栈）

架构分层（规划）：

```
任意搜索调用（MCP / CLI / agent）
        ↓
网关统一入口（/v1/search + MCP search，schema 发现）
        ↓
[记忆层]  先查 SQLite FTS5 → 命中直接返回
        ↓ 未命中
provider 注册表（SearXNG / 浏览器 / 免费 API / 付费 API）
        ↓ 搜索+综合 → 沉淀记忆 → 返回
```

## 状态

当前仓库处于**重构起点**：master 仅保留本文件，实现尚未开始。
需要旧实现请参考 `old` 分支与 `v1.1.0-legacy` tag。
