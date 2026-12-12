# Changelog

本文件记录 mysearch 的重要变更。格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)。

## [Unreleased]

### 固定（Fixed）
- **monitor panic**：`data/counters.json` 不存在时 `Providers`/`Blocks` 为 nil，首次 `Record` 触发 `assignment to entry in nil map` 崩溃
- **SearXNG 注册表过滤失效**：原按不存在的 `uptimeMonth` 字段过滤，导致永远回落 7 个写死清单；改用真实的 `http.grade` + `timing.initial.success_percentage`
- **注册表拉取失败时反复超时**：增加负缓存（失败只缓存 5 分钟），且拉取超时从 25s 降到 10s

### 新增（Added）
- **SearXNG 聚合实例源**：默认从 searx.space 官方注册表拉取（63 个实例），逐站标注推荐访问方式（`ech+moli` / `mihomo` / `direct`）并自动选出口
- **单站测试接口** `POST /api/searxng/test`：`{url, mode, query?}` → 真探一次（三种方式实测通过）
- **前端「SearXNG 聚合实例」区块**：列表 + grade + mode 徽章 + 逐站测试按钮
- **moli 专区**（前端 `kind=moli` 分组）：百度 / Bing / SearXNG / 360 / 搜狗 / 头条 / 神马 / 夸克 / Marginalia 共 9 个浏览器类源
- **配置校验器**：启动与保存配置时校验（端口/策略/kind/实例引用/代理池/egress JSON/default 指向），错误阻断并给出明细
- **健康检查** `GET /healthz`：版本/运行时长/模板与实例数，配置异常返回 503
- **工程链**：Makefile、systemd user 单元、安装脚本、bootstrap 一键安装、Dockerfile + compose、CI/Release workflow、发布脚本、部署指南
- **测试**：19 个包全绿（解析器 / memory / score / provider / gateway / MCP / mihomo / server API 集成 / config / monitor / moli CLI）

### 变更（Changed）
- 默认模板定义抽到 `internal/config.DefaultTemplates()` 作为**单一事实来源**，`config.example.json` 由 `make example-config` 生成（消除双份维护）
- 实例支持 `extra.egress` 出口映射（`{"mihomo":"...","ech":"..."}`），按每站标注自动选路
- `ipFamily` 出口配置真正生效（此前是死代码，填了没效果）：`ipv4` / `ipv6` / `any`
- 发布职责统一：`release.sh` 只做本地构建 + 打 tag，产物与 GitHub Release 由 CI workflow 负责

### 安全（Security）
- **依赖漏洞清理**：govulncheck 扫描发现 21 个漏洞（Go 标准库 `net/http`/`crypto/x509` 在 go1.26.5 有公开漏洞）→ 工具链锁定 `go1.26.12+`；`klauspost/compress` 升到 1.20.2。两仓库现为 **No vulnerabilities found**，CI 里 govulncheck 改为阻断式
- **前端 TDZ 崩溃**：`tplFields` 在 `templateList` 声明前计算 → 配置页一打开就 ReferenceError 白屏（类型检查抓出，浏览器实测确认修复）

### 工程（Engineering）
- 首个正式 tag `v0.1.0`（相对 `v1.1.0-legacy` 的重写实现）
- CI 修复：`matrix` 的 GOOS/GOARCH 拆分、`systemd` 校验不再要求 ExecStart 二进制已存在、版本号注入校验（防 `-X main.version` 静默失效）
- Docker：`.dockerignore` 排除 `node_modules`、`GOPROXY` 国内镜像；镜像本地实跑通过（42.9MB，容器 `/healthz` 正常）

### 安全（Security）
- **echproxy 仓库曾误提交 CA 私钥**：已停止跟踪 + `git filter-repo` 清历史 + 强推 + **轮换 CA**

## [0.1.0] — 2026-12-13

首个完整版本（相对 `v1.1.0-legacy` 的重写实现，73 个提交）。

### 新增（Added）
- 带记忆的多 provider 元搜索网关：模板/实例模型、SQLite FTS5 记忆层、可信度评分
- MCP Streamable HTTP 服务与统一 HTTP API
- React 前端（搜索 / 总览 / 知识库 / 配置 / 代理池 / 日志 / 设置）
- 监控：请求计数、状态块、供应商分布、进程内存
- 代理池与 mihomo 配置导入
- **moli 真浏览器专区**：9 个浏览器类源（百度/Bing/SearXNG/360/搜狗/头条/神马/夸克/Marginalia）
- **SearXNG 聚合实例源**：从 searx.space 注册表拉取（63 个），逐站标注访问方式并自动选出口
- **配套 echproxy 节点**：DoH + ECH + 浏览器指纹（独立仓库 `chentianxiong123/echproxy`）

[Unreleased]: https://github.com/shennian-studio/mysearch/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/shennian-studio/mysearch/releases/tag/v0.1.0
