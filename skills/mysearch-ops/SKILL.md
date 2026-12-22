---
name: mysearch-ops
description: 维护与运维 mysearch（元搜索网关）——搜索/知识库/搜索库操作、供应商排障、服务启停与健康检查、配置变更、备份恢复。当需要"用 mysearch 搜索"、"查搜索库/知识库"、"某个搜索源报错/被封"、"网关起不来/健康检查"、"改配置/加供应商"、"备份数据库"时使用。触发词：mysearch、元搜索、search_lib、搜索库、知识库、moli、searxng、provider、供应商、网关、gateway。
---

# mysearch 运维手册

mysearch 是带自建搜索库的多 provider 元搜索网关：Go 单二进制 + React 前端内嵌，
对外同时提供 HTTP API（41 路由）与 MCP（3 工具：`search` / `lib_search` / `webfetch`）。

**本手册面向 AI Agent**：所有操作优先用 `mysearch-cli`（默认输出 JSON，可直接解析）。

## 0. 先决条件

```bash
# CLI 是否可用
mysearch-cli help

# 服务是否在跑（返回 JSON，ok=true 才继续）
mysearch-cli health

# 服务地址/令牌：环境变量优先
export MYSEARCH_URL=http://127.0.0.1:8788   # 默认值
export MYSEARCH_TOKEN=...                     # 服务端启用鉴权时必填
```

**鉴权要点**：
- 服务端配了 `token` 后，`/api/*` 与 `/mcp` 全需 `Authorization: Bearer <token>`；
  `/healthz` 豁免（存活探针，任何人可探活）。
- `mysearch-cli health` 同时做存活 + **鉴权自检**：`auth_ok` 字段才代表令牌正确。
- 浏览器首次访问会弹令牌输入框（存 localStorage），不是白屏。
- 鉴权失败次数在 `/api/monitor/overview` 的 `auth_failures`——被爆破能看见。
- **限流**：429 + `Retry-After`；命中次数 `rate_limited`。webfetch 配额独立且更严
  （每次起浏览器进程）。反代后面要设 `trustProxyHeaders: true`，否则全算代理 IP。
- 配了 token 且监听 0.0.0.0 时，服务自动收回 127.0.0.1（fail-safe）。

服务未运行时的标准处置（**不要盲目重启**，先看状态）：

```bash
mysearch-cli health || echo "服务未运行"
# 检查进程与端口
pgrep -af "mysearch -port" ; ss -ltnp | grep 8788
# 启动（工作目录 = 仓库根，config.json 在此）
cd <repo> && ./mysearch -port 8788
```

## 1. 搜索（最常用）

```bash
mysearch-cli search "查询词"                    # 搜索库优先，未命中走上游
mysearch-cli search "查询词" --provider baidu-moli --max 5
mysearch-cli search "查询词" --fresh            # 跳过搜索库，直连上游（要最新结果时用）
```

**读结果**：输出是 JSON，`results[]` 每项含 `title`/`url`/`snippet`/`engine`/`display_url`；
顶层 `provider` 是实际命中的源，`from_lib=true` 表示命中本地搜索库。

**选 provider**：`mysearch-cli templates` 列出全部模板名。

## 2. 搜索库与知识库（本地，不联网）

```bash
mysearch-cli lib search "查询词" --max 10      # 搜索库
mysearch-cli lib stats                         # 条目数/命中统计
mysearch-cli knowledge "查询词"                # 知识库（倒排索引）
```

库里的条目是**历史沉淀**：来源引擎、引用时间、命中次数都在。

**先理解数据，再决定动作。** 引擎不判断"什么算该清理"——同一份数据，
有人想清、有人想留，都对。它只把事实摊开，规则由你自己写。

```bash
# 1) 看数据长什么样（只陈述事实，无判定）
mysearch-cli lib shape                          # 总条数/不同内容/不同URL/不同查询/重复行/时间跨度
mysearch-cli lib facets                         # 各维度取值分布：query / provider / source_type / day
mysearch-cli lib facets --limit 30 --provider mcp-tavily   # 限定来源看分布

# 2) 把"我认为该清"写成一条规则（引擎零预置，规则全部自己写）
mysearch-cli lib rule-save --name 清掉探针查询 --query test --note 我自己判断这些是探针
mysearch-cli lib rules                          # 看我写过哪些规则
mysearch-cli lib rule-toggle --name 清掉探针查询 --off      # 停用（不删规则，只关掉）
mysearch-cli lib rule-rm --name 清掉探针查询                # 删规则（不动数据）

# 3) 预演：如果执行会命中多少、长什么样（绝不删数据）
mysearch-cli lib preview                        # 只看启用中的规则
mysearch-cli lib preview --all                  # 含停用的

# 4) 我确认了才动手
mysearch-cli lib apply --name 清掉探针查询 --dry-run
mysearch-cli lib apply --name 清掉探针查询
```

一次性清理（不落规则）也可以，条件 AND 组合、至少给一个：

```bash
mysearch-cli lib purge --query test --dry-run   # 预览命中数与样本
mysearch-cli lib purge --query test             # 真删
mysearch-cli lib purge --provider duckduckgo-moli
mysearch-cli lib purge --before 1766400000000   # Unix 毫秒
mysearch-cli lib purge --title-like Login --dry-run

# 空间与索引维护（不改变内容）
mysearch-cli lib vacuum    # 回收已删数据占用的磁盘（SQLite 删行不自动缩文件）
mysearch-cli lib resync --confirm-rebuild   # 重建索引（分钟级！唯一补建入口，不加参数会被拒绝）
mysearch-cli lib dedup --dry-run               # 预览：会合并多少条完全重复
mysearch-cli lib dedup                         # 按 content_hash 去重（保留最早）
mysearch-cli lib delete --hash <content_hash>  # 删单条
mysearch-cli lib import --file results.json    # 批量导入
```

**安全语义（写进代码的约束，不要绕过）**：
- 规则表初始为空。引擎**不预置任何规则**，也没有任何"自动清理"路径。
- `purge` / `rule-save` 空条件直接报错拒绝，绝不无条件清库。
- 所有破坏性操作支持 `?dry_run=1`，返回命中数 + 样本标题，不动数据。
- `purge` 删行时按 `content_hash` 复核：同内容若仍有其它快照，**保留索引文档**
  （content_hash 在表中不唯一），避免剩余条目搜不到。
- `dedup` 只合并"标题+URL+摘要全同"的条目；同 URL 不同摘要视为不同快照，不合并。
- 规则执行只有 HTTP/CLI 两个显式入口，没有任何定时或自动触发。

**给 AI 的提醒**：不要替使用者决定哪些数据"该清"。先跑 `lib shape` + `lib facets`
把事实给他，规则让他自己定。看起来像模板的标题（如 `Error code 30068`）很可能
是真资料，不要凭字面猜。

### 索引：只跑增量，重建必须显式确认

**默认一律增量。自动路径永远不重建。** 重建只有一个人工入口，且必须加 `--confirm-rebuild`。

| 场景 | 行为 | 说明 |
|---|---|---|
| 导入 / 新增条目 | **增量**：追加新段 | 旧段一个字节都不改（实测旧段改写数 = 0） |
| 删除条目 | **增量**：打删除标记 | 不重写整库 |
| 服务重启 | **增量**：只 `Open` | 段文件 md5 重启前后一致，不重扫 |
| 启动对账（`startupReconcile`） | **只清残留，不补建** | 删掉 bleve 里 SQLite 已无的孤儿文档；缺的文档只打日志，不补 |
| `lib resync --confirm-rebuild` | **重建** | 唯一补建入口，会补齐所有缺失文档 |
| 索引目录丢失 | 需人工重建 | 服务能起，但本地检索结果为空/不全，需手动 resync |
| 索引文件损坏 | 需人工重建 | 见下方警告，不会自动重建 |

**为什么增量是安全的**：`search_lib` 表的 `content_hash` 就是索引文档 ID，一行对应一个文档。增删改都只影响那一行，没有"整库一致性"需要靠重建来保证。所以重建**不是**常规维护动作。

**启动不再自动补建**（这条曾经不成立，2026-12 改的）。以前 `New()` 会调 `Resync()` 补全部缺失文档，索引目录一丢就在无人确认的情况下跑几分钟。现在启动只清理残留，缺多少条只打一行日志：

```
searchlib: 索引缺 5 条，启动不自动重建。需要时显式执行: mysearch-cli lib resync
```

看到这行说明索引不全（本地检索会漏结果），要不要重建由你决定。

**重建有多贵（arm64 手机实测，8363 行 / 32MB 文本）**：

| 方式 | 耗时 |
|---|---|
| 正常重启（有索引） | **约 2.6 秒** |
| 全量重建（`Resync` 分批补索引） | **约 265 秒** |
| 全量重建（改回逐行 `Index()`） | 约 329 秒 |

**不要把重建慢归咎于"提交次数"**。补索引走 `Batch`（每批 500 条）比逐行写只快约 20%；真正的成本是 CJK 分词本身——32MB 中文文本要在手机 CPU 上逐字切词，分批省不掉这部分。想让重建更快只能并行分词，那是另一件事，没做。

**重建怎么跑**：

```bash
mysearch-cli lib resync                      # 会拒绝，提示需要确认
mysearch-cli lib resync --confirm-rebuild    # 确认后才真跑，分钟级
```

返回 `{"ok":true,"removed":0,"added":8363}`：`added` 就是补建条数，>0 说明这次是重建。

**警告：索引损坏时不会自动重建。** `initBleve` 打不开索引就退回 SQLite LIKE，服务照常起、结果照常出，只是中文检索质量悄悄变差，日志只有一行 warn。判断方法：

```bash
mysearch-cli lib index-stats   # 返回 ok=false 或 doc_count 异常偏小 = 索引没在正常工作
```

真要恢复，删掉 `search_lib.db.bleve` 目录，**然后显式跑一次** `mysearch-cli lib resync --confirm-rebuild`。注意：光删目录重启**不会**自动重建了，必须显式跑那一次。删索引目录本身是安全的（数据在 SQLite 里），但重建是分钟级，挑闲时做。

**词频表（`df`）另算，不要和索引混为一谈**：它是给 Lua 排序器判断稀有词用的内存统计，落盘在 `search_lib.db.df.json`。重启只对新增行补分词；删除时按行**增量扣减**（把被删内容的词各减 1，减到 0 就摘掉），不为删几行就让整张表重算。缓存文件删掉也无害，只是下次首查慢一次。

**颗粒度原则**：增、删、改都只动受影响的那部分，不许"一点变动就整表/整索引作废重来"。全量重算是例外，只在增量路径本身失败时兜底。

### 库优先（缓存层）怎么开：阈值让使用者给，不要替他填

`search.libFirst` 只决定"要不要先查库"，**够不够格由 `search.libFirstPolicy` 决定**。
引擎不预置标准答案——同一个阈值在小库上对、在大库上就是错的。

```json
"libFirst": true,
"libFirstPolicy": { "minResults": 3, "maxAgeDays": 90, "minScore": 0.3, "maxResults": 0 }
```

判定顺序：`MaxAgeDays` 剔旧 → `MinScore` 剔低相关 → `MinResults` 看够不够 → `MaxResults` 截断。
**任何一步不达标就落外网，不是"返回少量结果"。**

按体量给的起点值（不是标准答案，库用途不同最优点会漂）：

| 库体量 | minResults | maxAgeDays | minScore | 说明 |
|---|---|---|---|---|
| < 1000 条 | 1 | 0 | 0 | 命中就赚到，小库更新慢，别设过期 |
| 1000-1万 | 3 | 90 | 0.3 | 当前状态；1-2 条多为弱相关残留 |
| > 1万 | 5 | 60 | 0.4 | 库大后命中变容易但质量降，门槛抬高 |

不建议开启：库刚大量导入未验证、需要最新结果（新闻/行情/版本号）、
来源以语义搜索为主（mcp-parallel / exa / omp-websearch，字面锚点弱）。

观察效果：`curl -s localhost:8788/api/monitor/lib`（命中率）+ `lib shape`（体量）。
想单独验证"库里到底有什么"，用 MCP `lib_search` 或 `lib search`，与开关无关。

详见 `docs/缓存层策略-可开可关与体量建议.md`。


## 3. 排障：某个源不好用

**顺序：先看监控，再测单源，再看 moli/代理。**

```bash
# 1) 供应商健康与冷却状态
mysearch-cli monitor providers

# 2) 熔断/封禁记录
mysearch-cli monitor blocks

# 3) 整体成功率（低了说明上游普遍有问题，不是单个源）
mysearch-cli monitor overview

# 4) 单独测某个源（指定 provider 搜索，看是否只有它失败）
mysearch-cli search "test query" --provider <名字>
```

**moli 类源（baidu-moli 等）额外检查**：

```bash
mysearch-cli moli status          # 二进制存在？版本？进程内存？
mysearch-cli moli restart         # 浏览器进程卡死 / cookie 失效
mysearch-cli moli enforce         # tab 超限或 RSS 超限 → 立即施限
mysearch-cli moli instances       # SearXNG 聚合实例表
mysearch-cli moli test --url https://example.com --mode direct
```

`--mode` 三种出口：`direct`（直连）/ `mihomo`（走代理池）/ `ech`（ECH + moli）。

**判断逻辑**：
- 只有某个源失败 → 该源被封/冷却 → `monitor providers` 看冷却倒计时
- 全部源失败 → 查 `moli status`（浏览器）或代理出口（`proxy test`）
- 成功率正常但结果差 → 搜索库命中旧内容 → 用 `--fresh`

## 4. 服务运维

```bash
mysearch-cli status                  # 进程/pid/版本/配置路径/库路径
mysearch-cli service reload          # 改完 config.json 后热更新（不必重启）
mysearch-cli service restart         # 需要重启才生效的变更
mysearch-cli logs --tail 50          # JSONL 搜索日志
```

**改配置的流程**：
1. 编辑 `config.json`（模板/实例/代理池）
2. `mysearch-cli service reload`
3. `mysearch-cli templates` 确认新模板生效
4. `mysearch-cli search "x" --provider <新模板>` 验证

配置校验失败时服务会**拒绝启动**并打印具体错误（哪个实例指向了不存在的模板等）。

## 5. 数据库运维

```bash
mysearch-cli lib index-stats         # 倒排索引统计
mysearch-cli lib journal-mode        # SQLite journal 模式（wal|delete|memory|off）
mysearch-cli monitor lib             # 库监控
```

备份/恢复用独立工具（不进 API）：

```bash
mysearch-backup --db <搜索库路径> --out <备份路径> --verify
mysearch-backup --db <搜索库路径> --restore <备份路径>
```

库路径看 `mysearch-cli status` 的 `db_path`（默认与 config.json 同目录的 `search_lib.db`）。

## 6. MCP（当你要以协议方式调用）

```bash
mysearch-cli mcp-tools                                  # 列全部工具（权威清单，别背名字）
mysearch-cli mcp search --arg:query="golang" --arg:max_results=3
mysearch-cli mcp lib_search --arg:query="golang"        # 只查本地库，零额度消耗
mysearch-cli mcp webfetch --arg:url="https://example.com"
```

**只暴露 3 个工具**（`internal/mcp/server_test.go` 有断言守着）：

| 工具 | 是否打上游 | 用途 |
|---|---|---|
| `search` | 是 | 正常搜索。策略（轮询/聚合、冷却、代理、出口）全在服务端配置 |
| `lib_search` | **否** | 只查已入库历史结果，不耗额度。要"以前查过的东西"用它 |
| `webfetch` | 是（抓单个 URL） | moli 渲染取正文，只返回不入库 |

没有 `search_<模板名>`、`search_all`、`knowledge_search`、`lib_import`、`lib_dedup`
这些工具——需要这些能力请用 HTTP API 或 `mysearch-cli`。

## 7. 抓正文（不存储）

```bash
mysearch-cli fetch https://example.com --chars 3000
```

用 moli 真浏览器渲染 + readability 提取主文本。**只返回不存储**，不进搜索库。
单发请求，不走 serve 复用。

## 8. 开发与自检（改代码时）

```bash
make build          # 前端 + 后端（含 embed 同步）
make test           # 单元测试
make check          # fmt-check + vet + test
go build ./... && go test ./...
cd web && npx tsc --noEmit && npx vitest run
```

**改前端后必须**：`make build`（前端产物要 embed 进二进制），否则 UI 是旧的。

## 9. 硬约束（不要违反）

- **不要 `pkill -f mysearch`**：会连带杀掉自己的 shell。用精确 pid
  （`pgrep -f "^\./mysearch -port 8788"`）。
- **moli serve 是网关的子进程**：网关重启会重建它，不要单独起第二个占 9222 端口。
- **不要手动改 SQLite**：`search_lib.db` 由服务持有，用 `lib` 子命令操作。
- **不要跑 `go mod tidy` 顺手改依赖**：先确认是否有孤儿依赖（`staticcheck -checks U1000`）。
- **删代码前先确认无消费者**：前端用 `tsc --noEmit --noUnusedLocals --noUnusedParameters`，
  后端用 `staticcheck -checks U1000 ./internal/... ./cmd/...`。
- **API 路径未命中返回 404 JSON**（不是 SPA HTML）：拼错路径会立刻暴露，别忽略。

## 10. 关键概念

| 概念 | 含义 |
|---|---|
| 模板 template | 能力定义（`bing`/`baidu-moli`/`searxng`…），21 种类型 |
| 实例 instance | 模板的一个具体部署（凭证/出口/代理池） |
| 搜索库 search_lib | 自建累积库：SQLite 元数据 + bleve 中文倒排；单层，无 TTL |
| 知识库 knowledge | 沉淀的搜索理解与来源（倒排检索） |
| moli | 真无头浏览器（跑 JS/PoW），网关托管 serve 生命周期 |
| fresh | 显式绕过搜索库，直连上游 |
| provider | 实际命中的来源引擎（baidu-moli/bing/…） |

## 11. 排障速查表

| 症状 | 先查 | 常见原因 |
|---|---|---|
| 搜索无结果 | `monitor overview` | 全部源被封 → 查 `moli status` + 代理 |
| 结果是旧内容 | 加 `--fresh` | 搜索库命中（正常行为） |
| 某源一直失败 | `monitor providers` | 冷却中/验证码/代理出口不通 |
| moli 源全挂 | `moli status` → `moli restart` | 浏览器进程死/CDP 无响应 |
| 服务起不来 | 看启动日志 | config 校验失败（打印了具体错误） |
| 端口被占 | `ss -ltnp \| grep 9222` | 残留的 moli serve |
| 前端显示旧内容 | `make build` | 前端产物没 embed |
| DB 写不进去 | `lib stats` + `status.db_path` | 库路径/权限 |
| 所有请求 401 | `health` 看 `auth_ok` | 令牌缺失/错误；看 `monitor overview` 的 auth_failures |
| 收到 429 | `monitor overview` 看 rate_limited | 触发限流；看 `rate_limit.clients` 判断是否被单客户端刷 |
| 反代后所有人一起被限流 | 检查 trustProxyHeaders | 反代后需开 true（否则全算代理 IP） |
| 局域网访问不了 | `status` 看 bind | 配了 token 已自动收回 127.0.0.1（fail-safe），走反向代理 |
