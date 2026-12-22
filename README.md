# mysearch — 带累积搜索库的多 provider 元搜索网关

一个 **JSON-first**、**带累积搜索库**、**多 provider** 的增强版元搜索网关。
Go 单二进制部署，React 前端 `embed` 内嵌；对外暴露统一的搜索 MCP 工具 + HTTP API + AI 专用 CLI。

> 前身为 `searxng-mcp`（Python MCP Server v1.1.0），旧代码已归档在 [`old`](https://github.com/shennian-studio/mysearch/tree/old) 分支与 `v1.1.0-legacy` tag。本仓库是重写后的新实现。

## 核心特性

- **自建搜索库（searchlib）**：SQLite + bleve 中文倒排。默认**不参与检索路径**（只作历史档案），
  显式开启 `search.libFirst` 后才先查库，且是否采纳由 `search.libFirstPolicy` 的阈值决定——
  不达标一律打外网，不拿少量旧结果糊弄
- **只积累不消亡**：不设 TTL，只记 `created_at`/`last_hit_at`/`hit_count`；`fresh=true` 由调用方显式跳过库直接打上游
- **搜索库沉淀**：外网搜索结果按 `cacheFill` 策略沉淀进搜索库；搜索库自身查询结果绝不回写（无自循环）
- **可信度评分**：结果多/多引擎命中/有 answer → 初始可信度高；同 query 重复搜索直接命中
- **多 provider 注册表**：供应商 = 模板（能力定义）+ 实例（凭证/出口），沿用 myrelay 设计
- **代理池**：命名代理池，实例引用；round-robin + 冷却熔断（复用 mycast httptool 思路）
- **Moli 真浏览器专区**：9 个浏览器类源（百度/Bing/SearXNG/360/搜狗/头条/神马/夸克/Marginalia）；`moli` 支持两种路径——**cli 一次性**（每请求起进程跑完即退）与 **serve 常驻**（CDP 复用 + cookie 自愈 + 验证码熔断），`config.moli.mode` 选择；前端按 `kind=moli` 单开专区
- **Moli 强依赖管理闭环**：serve 模式由网关托管生命周期（`Start/Stop/Restart` + `waitReadyLocked` CDP 就绪探测），30s 周期**健康检查自动拉起**（进程死/CDP 无响应→重启）+ **施限**（tab>8 关最旧 / RSS>1024MB 重启）；前端系统 tab 有 MOLI 管理卡（状态/版本/标签页/内存 + 重启/施限）。mihomo 是**弱依赖**（可选出口代理），moli 是**强依赖**（我们管理，重点配置）
- **按需抓正文（webfetch）**：`moli` 真浏览器渲染 + 提取主文本（readability 去广告/导航），**只返回不存储**；正文不进搜索库、不写盘。webfetch 是**单发**（每请求一次，不走 serve 复用）
- **SearXNG 聚合表**：默认从 searx.space 官方注册表拉实例（当前 63 个），**逐站标注推荐访问方式**（`ech+moli` / `mihomo` / `direct`）并自动选出口；支持单站真探测试
- **ECH 出口节点**：配套独立项目 [echproxy](https://github.com/chentianxiong123/echproxy)，DoH 解析真实 IP + ECH 加密 SNI + uTLS 浏览器指纹，绕 DNS 污染与 SNI 阻断
- **SearXNG 作为上游**：不 fork、不继承 AGPL 代码，仅调用其公开接口/页面
- **MCP Streamable HTTP**：暴露 3 个工具——`search`（正常搜索，策略在服务端）、`lib_search`（只查本地库、零额度消耗）、`webfetch`（抓正文只返回不存储）
- **单部署**：React 前端编译产物由 Go `go:embed` 内嵌，一个二进制搞定

## 快速开始

```bash
# 一键构建（前端 + 后端，前端产物自动 embed 进二进制）
make build

# 运行（首次会自动写默认 config.json + search_lib.db）
./mysearch                      # 默认 0.0.0.0:8788
./mysearch -config /path/to/config.json

# 安装（含面向 AI 的 CLI）
make install                    # mysearch / mysearch-cli / mysearch-backup / mysearch-fetch

# 开发与检查
make test        # 单元测试
make check       # fmt-check + vet + test
```

### AI/脚本专用 CLI（`mysearch-cli`）

一个二进制覆盖 **全部 HTTP 端点 + MCP 协议**，默认输出 JSON（可直接被 AI 解析）：

```bash
mysearch-cli health                              # 存活探针
mysearch-cli search "golang 教程" --max 5        # 搜索
mysearch-cli search "golang 教程" --fresh        # 跳过搜索库直连上游
mysearch-cli lib search golang                   # 只查本地搜索库
mysearch-cli monitor providers                   # 供应商健康与冷却
mysearch-cli mcp search --arg:query="golang"     # MCP 协议调用
mysearch-cli help                                # 全部命令
```

完整命令表与 HTTP 端点对照见 [`docs/cli-reference.md`](docs/cli-reference.md)。
面向 AI Agent 的运维手册见 [`skills/mysearch-ops/SKILL.md`](skills/mysearch-ops/SKILL.md)
（排障流程、速查表、硬约束）。

**完整部署（systemd / Docker / 实例配置）见 [`docs/部署指南.md`](docs/部署指南.md)。**

配套组件（非本仓库，但浏览器类搜索源需要）：

| 组件 | 依赖 | 仓库 | 作用 |
|------|------|------|------|
| moli | **强依赖**（网关托管） | [lexmount/moli](https://github.com/lexmount/moli) | 真无头浏览器（跑 JS/PoW），cli 一次性 / serve 常驻 CDP 两模式 |
| echproxy | 中依赖（需境外源时） | [chentianxiong123/echproxy](https://github.com/chentianxiong123/echproxy) | ECH 出口节点（DoH 解析 + ECH 加密 SNI + 浏览器指纹） |
| mihomo | **弱依赖**（可选代理） | [MetaCubeX/mihomo](https://github.com/MetaCubeX/mihomo) | 可选出口代理（`config.webFetch.proxy` / `proxyPools` 引用） |
| searxng | 弱依赖（默认公共实例） | [searxng/searxng](https://github.com/searxng/searxng) | 上游聚合实例（公共实例清单见 docs，自建可选） |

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
  "memory": { "dbPath": "search_lib.db", "maxResults": 10 }
}
```

- `templates[*].type`（21 个）：
  - **抓取源（自己发 HTTP）**：`duckduckgo` / `bing` / `searxng` / `local`
  - **无头浏览器源（moli 专区，kind=`moli`）**：`baidu-moli` / `bing-moli` / `searxng-moli` / `so360-moli` / `sogou-moli` / `toutiao-moli` / `shenma-moli` / `quark-moli` / `marginalia-moli`
  - **API 源（调服务商）**：`firecrawl` / `tavily` / `exa` / `parallel` / `brave` / `serper` / `diffbot` / `google-pse`
  - 注册表见 `internal/provider/registry.go`，API 型实现见 `internal/provider/api.go`
  - SearXNG 类源默认从 **searx.space 聚合表**拉实例，按每站标注自动选出口（`ech+moli` / `mihomo` / `direct`），见 `docs/searxng公共实例清单.md`
- `instances[*].proxyPool`：引用 `proxyPools` 的 key；空 = 直连
- `rateLimit`：请求限流（生产防护，防止单个客户端刷爆服务）
  - `requestsPerMinute` 每客户端每分钟请求数（默认 120）；`burst` 突发容量（默认 20）
  - `webfetchPerMinute` / `webfetchBurst`：webfetch 独立配额（默认 10 / 3）——
    **每次 webfetch 都起一个 moli 浏览器进程**，是最贵的操作
  - `maxConcurrentSearch` / `maxConcurrentWebfetch`：全局并发上限（默认 8 / 2）
  - `trustProxyHeaders` 是否信任 `X-Forwarded-For`（**仅在确实位于反向代理之后时开启**，
    直接暴露时开启等于允许伪造 IP 绕过限流）
  - 触发限流返回 **429 + `Retry-After` 头**；命中次数在 `/api/monitor/overview`
    的 `rate_limited` 字段
- `token`：访问令牌（Bearer）。**留空 = 不启用鉴权**；填了之后所有 `/api/*` 与 `/mcp`
  都需携带 `Authorization: Bearer <token>`（也支持 `X-Mysearch-Token` 头 /
  GET 的 `?token=`）。多个令牌用 `tokens` 数组（轮换期新旧并存），或用环境变量
  `MYSEARCH_TOKEN`（逗号分隔，**优先于配置文件**，避免明文落盘）。
  ⚠️ 配了 token 却监听 `0.0.0.0` 时，服务会自动收回 `127.0.0.1` 并告警
  （要对外提供服务：用反向代理 + `allowUnauthenticated: true`）。
  含 token 的配置文件建议 `chmod 600`（启动时会检查并告警）。
- `memory.maxResults`：单次最大结果数（默认 10）；`dbPath` 搜索库路径（相对路径按配置文件目录解析）；`backupIntervalSec`/`backupKeep`/`dedupIntervalSec` 见备份/去重说明
- `moli`：`mode`（`cli` 一次性 / `cdp` serve 常驻）、`bin`（二进制路径）、`url`（serve 地址，如 `http://127.0.0.1:9222`）、`maxTab`（>8 关最旧）、`memoryLimitMb`（>1024 重启回收）、`cookieJar`（serve cookie 落盘）、`maxConcurrent`（cli 并发上限）
- `webFetch`：`proxy`（出口代理，如 `mihomo-jp`）/ `proxyDomains`（域名级代理）/ `defaultMode`（`direct`/`proxy`）；webfetch 单发走 cli 抓取

## API

| 端点 | 方法 | 说明 |
|---|---|---|
| `POST /api/search` | POST | `{query, provider?, max_results?, fresh?}` → `Outcome` |
| `POST /api/webfetch` | POST | `{url, wait_ms?}` → `{title, text, html_len, text_len}`（只抓不存） |
| `GET /api/knowledge?q=...` | GET | 只查本地知识库（倒排检索） |
| `GET /api/status` | GET | 网关健康/模板/实例数 |
| `GET /healthz` | GET | 存活探针（ok/pid/version/uptime） |
| `GET /api/config` | GET | 运行时配置快照 |
| `GET /api/settings` | GET | 完整设置（模板/实例/代理池/Web 偏好） |
| `GET /api/moli/status` | GET | moli 可执行检测 + 版本 + 运行中进程内存 |
| `GET /api/searxng/instances` | GET | SearXNG 聚合实例表（含每站推荐访问方式标注） |
| `POST /api/searxng/test` | POST | `{url, mode, query?}` → 单站连通性真探（mode: direct / mihomo / ech+moli） |
| `GET /api/monitor/overview` | GET | 请求计数/成功率/状态块 |
| `GET /api/logs` | GET | JSONL 搜索日志 |
| `GET /api/service/status` | GET | 进程状态（pid/uptime/版本/路径） |
| `POST /api/service/reload` | POST | 重载配置（实例/模板/代理池热更新） |
| `POST /api/service/restart` | POST | 重启网关 |
| `POST /api/moli/control?action=start\|stop\|restart` | POST | moli serve 生命周期控制 |
| `POST /api/moli/enforce` | POST | 立即施限（tab 超限关最旧 / RSS 超限重启） |
| `GET /api/lib` | GET | 搜索库查询 |
| `POST /api/lib/import` | POST | 结果侧载入库（LibPage，results 批量） |
| `POST /api/lib/import-items` | POST | items 批量导入（KnowledgePage，统一 search_lib 命名） |
| `POST /api/lib/dedup` | POST | 搜索库去重（按 content_hash） |
| `GET /api/lib/index-stats` | GET | 倒排索引统计 |
| `GET /api/lib/index-dict` | GET | 词典统计（分词/词频） |
| `GET /api/lib/index-doc` | GET | 文档索引统计 |
| `GET /api/lib/journal-mode` | GET | 搜索库 SQLite journal 模式 |
| `GET /api/monitor/overview` | GET | 请求计数/成功率/状态块 |
| `GET /api/monitor/providers` | GET | 供应商状态（冷却/健康） |
| `GET /api/monitor/blocks` | GET | 熔断/封禁记录 |
| `GET /api/monitor/lib` | GET | 搜索库监控（条目数/索引统计） |
| `GET /api/monitor/memory` | GET | 记忆库监控 |
| `GET /api/memory/processes` | GET | 系统进程（moli/echproxy 等内存） |
| `GET /api/templates` | GET | 模板清单 |
| `POST /api/proxy/mihomo/preview` | POST | 预览 mihomo listeners（不写任何东西） |
| `POST /api/proxy/mihomo/import` | POST | 把 mihomo listeners 创建成代理池 |
| `POST /api/proxy/test` | POST | 走指定代理做连通性测试 |
| `GET /api/webfetch` | GET | webfetch（按需抓正文，只返回不存储） |
| `POST /mcp` | POST | MCP JSON-RPC（initialize / tools/list / tools/call） |

`Outcome` 字段：`results[]`（title/url/display_url/snippet/position/engine…）、`answer`、`provider`、`from_lib`、`confidence`。

## MCP 工具

只暴露 **3 个**工具（`internal/mcp/server_test.go` 断言守着，多一个都会挂测试）：

| 工具 | 打上游 | 说明 |
|---|---|---|
| `search` | 是 | `{query, max_results?}`。轮询/聚合、冷却、代理、出口全由服务端配置决定，调用方只管查询词 |
| `lib_search` | **否** | `{query, max_results?}`。只检索已入库的历史结果，不耗额度、不受限流影响 |
| `webfetch` | 是（单 URL） | `{url, wait_ms?}`。moli 渲染 + 提取主文本，**只返回不存储** |

**没有** `search_all` / `search_<provider>` / `search_local` / `knowledge_search` /
`lib_import` / `lib_dedup` 这些工具。按供应商指定搜索、库导入去重等能力请走
HTTP API 或 `mysearch-cli`（见 `docs/cli-reference.md`）。

「本地库优先当缓存」是服务端开关 `search.libFirst` + `search.libFirstPolicy`
（默认关），不需要额外工具——阈值怎么定见
[`docs/缓存层策略-可开可关与体量建议.md`](docs/缓存层策略-可开可关与体量建议.md)。

MCP 客户端配置：
```json
{ "mcpServers": { "mysearch": { "url": "http://<host>:8788/mcp" } } }
```

## 开发与质量

```bash
make test        # Go 单元测试（-cover）
make check       # gofmt + go vet + go test + 前端 typecheck + 前端单测
cd web && npm run test   # 前端单测（vitest：routes/i18n/api）
```

- **CI**（`.github/workflows/ci.yml`）：gofmt + go vet + go test（-coverprofile）+ govulncheck + 前端 typecheck + **前端单测** + **覆盖门槛**（非 cmd 包禁 0%）+ config.example 同步 + systemd 校验 + 全新环境验收 + 文档自检；`build` job 交叉编译 linux/amd64+arm64 + 前端 dist 同步校验；`docker` job 构建镜像；`e2e` job 前端冒烟（workflow_dispatch）
- **覆盖现状**：contentextract/fetch 约 88%，backup/local/moli 等已补至 30-70%（provider/search HTTP 供应商集成归 e2e/verify-fresh）

## 目录结构

```
cmd/mysearch/        主服务入口（embed 前端）
cmd/mysearch-{fetch,backup,example}/  调试抓取 / 备份恢复 / 生成示例配置
internal/
  server/            网关 HTTP 端点 + 选路 + 记忆中间件
  search/            供应商实现（scrape 源 + 各引擎子包）
  provider/          API 型供应商（Brave/Serper/Firecrawl...）
  moli/              无头浏览器封装（cli 一次性 + serve/CDP + cookie 池 + 限流）
  searchlib/         自建搜索库（bleve 倒排 + LuaRanker 排序；历史档案 + 可选库优先）
  webfetch/          按需抓正文（moli 渲染 + readability 主内容）
  mcp/               MCP Streamable HTTP 服务
  config/  monitor/  score/  fetch/  contentextract/  httptool/  logx/  backup/
web/                 React 前端（src/pages + components + i18n zh/en）
deploy/              systemd 单元 + 部署/验收/发布脚本
docs/                部署指南 + 方案调研沉淀（docs/README.md 索引）
algorithms/          Lua 自定义排序脚本（searchlib LuaRanker 契约）
```

## 数据结构

搜索库 `search_lib` 单层承担**历史沉淀 + 可选库优先**（原独立 memory 表已清理，统一由 search_lib 承载）：

- **搜索库 `search_lib`**（自建）：`content_hash` 唯一 + title/snippet/display_url/
  position/score/published_at/favicon_url + `metadata.*` + `citation.*`（9router 命名风格），
  配 bleve 中文倒排索引（cjk 分词），SQLite LIKE 兜底。默认只作历史档案（用 `/api/lib`、
  MCP `lib_search`、CLI `lib search` 显式查）；开启 `libFirst` 后命中仍要过
  `libFirstPolicy` 阈值才采纳，否则照常打外网；
  外网搜索结果按 `cacheFill` 策略沉淀（`content_hash` 去重 UPSERT，无自循环），`local` 模板查询同库。
  只存轻量 snippet，**不存全文**（全文抓取另行处理）。

> 说明：`config.memory` 是**配置分组**（`maxResults` 搜索上限 / `backupKeep` 备份保留数 / `dbPath`），
> 不是独立记忆表。记忆沉淀统一走 search_lib。

## 设计边界

- **不** fork SearXNG（AGPL-3.0）：只通过 JSON API 接入
- **不**用向量/嵌入：纯倒排索引（bun:sqlite 思路移植到 Go modernc sqlite）
- **不**设 TTL：知识只积累；新鲜度由调用方 `fresh=true` 控制
- 记忆沉淀由 **search_lib 单层**承载（无独立 memory 表）
- 浏览器（Moli）作为独立 provider 通过 CDP 接入（serve 常驻），**不与网关同进程**（cli 一次性也独立进程）

## 原材料与致谢

- 代理池/供应商/MCP：照搬 `myrelay` 设计
- 搜索内核/HTTP 指纹：复用 `mycast` 的 `internal/search` + `internal/httptool`
- 旧版归档：`old` 分支 / `v1.1.0-legacy` tag

## License

当前**未指定开源许可证**（私有自用项目）。如需分发或二次使用，请先与作者确认授权。
