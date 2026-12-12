// mysearch：JSON-first、带记忆层的多 provider 元搜索网关。
// 单二进制部署，React 前端通过 embed 内嵌。
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"mysearch/internal/config"
	"mysearch/internal/logx"
	"mysearch/internal/memory"
	"mysearch/internal/monitor"
	"mysearch/internal/server"
)

//go:embed web
var webFS embed.FS

// version 构建版本，发行时 go build -ldflags "-X main.version=vX.Y.Z" 注入
var version = "dev"

func main() {
	cfgPath := flag.String("config", "config.json", "config file path")
	port := flag.Int("port", 0, "override port")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *port > 0 {
		cfg.Port = *port
	}
	ensureDefaultTemplates(cfg, *cfgPath)

	// 记忆层
	dbPath := cfg.Memory.DBPath
	if !filepath.IsAbs(dbPath) {
		dbPath = filepath.Join(filepath.Dir(*cfgPath), dbPath)
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		log.Fatalf("mkdir data: %v", err)
	}
	store, err := memory.Open(dbPath)
	if err != nil {
		log.Fatalf("open memory: %v", err)
	}
	defer store.Close()

	// 监控（请求计数 + 状态块 + 进程内存），持久化到 data/counters.json
	countersPath := filepath.Join(filepath.Dir(dbPath), "counters.json")
	mon := monitor.New(countersPath, 10, 20) // 20 格 × 10 分钟，照搬 myrelay
	gw := server.NewGateway(cfg, store, mon)

	// 内嵌前端：webFS 根是 web/，取 web/dist 子目录
	var web fs.FS
	if sub, err := fs.Sub(webFS, "web/dist"); err == nil {
		web = sub
	}
	// 日志器：相对目录相对 config 文件所在目录解析
	logDir := cfg.Log.Dir
	if !filepath.IsAbs(logDir) {
		logDir = filepath.Join(filepath.Dir(*cfgPath), logDir)
	}
	logger := logx.New(logDir)
	logger.SetLevel(logx.ParseLevel(cfg.Log.Level))
	server.BuildVersion = version

	srv := server.New(cfg, gw, web, logger)
	srv.SetConfigPath(*cfgPath)
	logger.System(logx.Info, "mysearch started", map[string]any{"bind": cfg.Bind, "port": cfg.Port, "pid": os.Getpid()})

	addr := fmt.Sprintf("%s:%d", cfg.Bind, cfg.Port)
	log.Printf("mysearch listening on %s (memory=%s)", addr, dbPath)
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

// templateDef 默认供应商定义
type templateDef struct {
	name, kind, label, upstream, keyURL, help string
	noAuth, optional                          bool
	cooldownMs                                int
	sourceKind                                string // scrape | api
	fields                                    []config.Field
}

// ensureDefaultTemplates 首次启动时写入默认供应商模板
// 来源分两批：scrape = 自己发 HTTP 抓取搜索引擎（bing/ddg/searxng）；api = 调搜索服务商 API/MCP
func ensureDefaultTemplates(cfg *config.Config, cfgPath string) {
	fieldsCX := []config.Field{{Key: "cx", Label: "搜索引擎 ID (cx)", Required: true}}
	fieldsMoli := []config.Field{
		{Key: "moli_bin", Label: "moli 路径", Help: "如 /usr/local/bin/moli；留空用 PATH 里的 moli"},
		{Key: "moli_wait_ms", Label: "等待毫秒", Help: "页面加载等待，默认 15000"},
	}
	// SearXNG 出口映射：mode -> 代理地址。聚合表按每站标注自动选出口。
	egressHelp := `JSON：{"mihomo":"http://192.168.31.213:10020","ech":"http://127.0.0.1:10090"}。mihomo=代理节点出口，ech=echproxy(DoH+ECH)出口`
	fieldsSearXNG := []config.Field{
		{Key: "instances", Label: "实例覆盖（逗号分隔）", Help: "留空则用 searx.space 聚合表（按每站标注自动选出口）"},
		{Key: "egress", Label: "出口映射", Help: egressHelp},
	}
	// SearXNG (Moli) 专用字段：实例池 + echproxy 出口节点（境外被封站必备）
	fieldsSearXNGMoli := []config.Field{
		{Key: "instances", Label: "实例覆盖（逗号分隔）", Help: "如 https://priv.au；留空默认 https://priv.au"},
		{Key: "moli_bin", Label: "moli 路径", Help: "如 /usr/local/bin/moli；留空用 PATH 里的 moli"},
		{Key: "moli_wait_ms", Label: "等待毫秒", Help: "页面加载等待，默认 15000"},
		{Key: "ech_proxy", Label: "echproxy 出口地址", Help: "如 http://127.0.0.1:10090；留空直连（境外被封站需填）"},
		{Key: "ech_ca", Label: "echproxy CA 路径", Help: "如 /tmp/echproxy/ca.pem；与 ech_proxy 连用"},
		{Key: "egress", Label: "出口映射", Help: egressHelp},
	}
	defs := []templateDef{
		{"baidu-moli", "baidu-moli", "百度 (Moli)", "", "https://www.baidu.com", "无头浏览器抓百度（百度 SERP 是 JS 渲染页，纯 HTTP 拿不到结果；需本机装 moli）", true, false, 0, "moli", fieldsMoli},
		{"bing-moli", "bing-moli", "Bing (Moli)", "", "https://www.bing.com", "无头浏览器抓 Bing（CLI 一次性 fetch，需本机装 moli；适合 plain HTTP 被挑战时）", true, false, 0, "moli", fieldsMoli},
		{"duckduckgo", "duckduckgo", "DuckDuckGo", "", "https://duckduckgo.com", "匿名 HTML 搜索，免 key", true, false, 0, "scrape", nil},
		{"bing", "bing", "Bing", "", "https://www.bing.com", "Bing HTML 搜索，免 key", true, false, 0, "scrape", nil},
		// SearXNG 公共实例 429 频繁，冷却学 SearXNG 自身的 suspended_times：1 小时
		{"searxng", "searxng", "SearXNG", "", "https://searx.space", "元搜索，双 feed 实例池（长冷却 1h）", true, false, 3600000, "scrape", fieldsSearXNG},
		{"searxng-moli", "searxng-moli", "SearXNG (Moli)", "", "https://priv.au", "无头浏览器抓 SearXNG HTML 结果页（经 echproxy 出口过 DoH+ECH+PoW；需本机装 moli 与 echproxy）", true, false, 3600000, "moli", fieldsSearXNGMoli},
		{"so360-moli", "so360-moli", "360搜索 (Moli)", "", "https://www.so.com", "无头浏览器抓 360 结果页（国内源直连；需本机装 moli）", true, false, 0, "moli", fieldsMoli},
		{"sogou-moli", "sogou-moli", "搜狗搜索 (Moli)", "", "https://www.sogou.com", "无头浏览器抓搜狗结果页（国内源直连；需本机装 moli）", true, false, 0, "moli", fieldsMoli},
		{"toutiao-moli", "toutiao-moli", "头条搜索 (Moli)", "", "https://www.toutiao.com", "无头浏览器抓头条结果页（国内源直连；需本机装 moli）", true, false, 0, "moli", fieldsMoli},
		{"shenma-moli", "shenma-moli", "神马搜索 (Moli)", "", "https://m.sm.cn", "无头浏览器抓神马结果页（国内源，夸克系；需本机装 moli）", true, false, 0, "moli", fieldsMoli},
		{"quark-moli", "quark-moli", "夸克搜索 (Moli)", "", "https://so.quark.cn", "无头浏览器抓夸克结果页（国内源，JS 渲染需等结果块；需本机装 moli）", true, false, 0, "moli", fieldsMoli},
		{"marginalia-moli", "marginalia-moli", "Marginalia (Moli)", "", "https://search.marginalia.nu", "无头浏览器抓 Marginalia 结果页（有等待墙；经 echproxy 或 mihomo 代理均可；需本机装 moli）", true, false, 0, "moli", fieldsMoli},
		{"firecrawl", "firecrawl", "Firecrawl", "", "https://firecrawl.dev", "keyless 免 key（每 IP 每日限额）", true, true, 0, "api", nil},
		{"tavily", "tavily", "Tavily", "", "https://tavily.com", "keyless 免 key / 有 key 1000 credits/月", true, true, 0, "api", nil},
		{"exa", "exa", "Exa", "", "https://exa.ai", "匿名 MCP 免 key / 有 key RESTful 语义搜索", true, true, 0, "api", nil},
		{"parallel", "parallel", "Parallel", "", "https://parallel.ai", "匿名 MCP 免 key，自带索引+长摘录", true, true, 0, "api", nil},
		{"brave", "brave", "Brave Search", "", "https://brave.com/search/api/", "独立索引，需 key 2000 次/月", false, false, 0, "api", nil},
		{"serper", "serper", "Serper", "", "https://serper.dev/", "Google 结果 JSON，需 key，注册送 2500 次", false, false, 0, "api", nil},
		{"diffbot", "diffbot", "Diffbot", "", "https://diffbot.com/pricing", "独立爬取索引，需 token 10000 credits/月", false, false, 0, "api", nil},
		{"google-pse", "google-pse", "Google PSE", "", "https://programmablesearchengine.google.com/", "Google 自定义搜索，需 key+cx", false, false, 0, "api", fieldsCX},
		{"local", "local", "本地搜索库", "", "", "基于 SQLite FTS5 的本地搜索历史库，只查不抓，不依赖外网", true, false, 0, "scrape", nil},
	}
	changed := false
	for _, d := range defs {
		if existing, ok := cfg.Templates[d.name]; ok {
			// 已有模板：刷新 kind（如 baidu/bing/searxng-moli 从 scrape 升级到 moli 专区）
			if existing.Kind != d.sourceKind {
				existing.Kind = d.sourceKind
				changed = true
			}
			continue
		}
		cfg.Templates[d.name] = &config.Template{
			Name: d.name, Type: d.kind, Label: d.label, Upstream: d.upstream,
			NoAuth: d.noAuth, OptionalKey: d.optional, KeyURL: d.keyURL, Help: d.help,
			Kind: d.sourceKind, CooldownMs: d.cooldownMs, Fields: d.fields, Enabled: true,
		}
		cfg.Instances = append(cfg.Instances, &config.Instance{
			ID: d.name + "-1", Template: d.name, Name: d.label, Enabled: true,
		})
		changed = true
	}
	if changed {
		if err := cfg.Save(cfgPath); err != nil {
			log.Printf("save default config: %v", err)
		}
	}
}
