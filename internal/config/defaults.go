package config

import "log"

// 默认供应商模板定义：单一事实来源。
//
//  - mysearch 启动时用它补全模板（EnsureDefaultTemplates）
//  - config.example.json 也由它生成（cmd/mysearch-example），避免两份维护

// TemplateDef 默认供应商定义
type TemplateDef struct {
	Name, Kind, Label, Upstream, KeyURL, Help string
	NoAuth, Optional                          bool
	CooldownMs                                int
	SourceKind                                string // scrape | api | moli
	Fields                                    []Field
	DefaultDisabled                           bool // 默认禁用（质量差/需密钥未配，新部署默认不开）
}

func defaultFields() (cx, moli, searxng, searxngMoli []Field) {
	cx = []Field{{Key: "cx", Label: "搜索引擎 ID (cx)", Required: true}}
	moli = []Field{
		{Key: "moli_bin", Label: "moli 路径", Help: "如 /usr/local/bin/moli；留空用 PATH 里的 moli"},
		{Key: "moli_wait_ms", Label: "等待毫秒", Help: "页面加载等待，默认 15000"},
		{Key: "moli_mode", Label: "抓取通道", Help: "cli=一次性进程（支持 --http-proxy 代理）；cdp=常驻浏览器（直连，不支持代理）。空=跟全局 moli.mode。走代理的实例设 cli", Options: []string{"", "cli", "cdp"}},
		{Key: "egress", Label: "出口映射", Help: `JSON：{"mihomo":"http://192.168.31.213:10007","ech":"http://127.0.0.1:10090"}。mihomo=代理节点出口，ech=echproxy(DoH+ECH)出口；留空用实例 proxyPool`},
	}
	egressHelp := `JSON：{"mihomo":"http://192.168.31.213:10020","ech":"http://127.0.0.1:10090"}。mihomo=代理节点出口，ech=echproxy(DoH+ECH)出口`
	searxng = []Field{
		{Key: "instances", Label: "实例覆盖（逗号分隔）", Help: "留空则用 searx.space 聚合表（按每站标注自动选出口）"},
		{Key: "egress", Label: "出口映射", Help: egressHelp},
		{Key: "annotations_file", Label: "标注文件", Help: "嗅探器输出的 JSON（echproxy run/sniff -annotations）；填了就用它覆盖内置标注"},
	}
	searxngMoli = []Field{
		{Key: "instances", Label: "实例覆盖（逗号分隔）", Help: "留空则用 searx.space 聚合表（按每站标注自动选出口）"},
		{Key: "annotations_file", Label: "标注文件", Help: "嗅探器输出的 JSON（echproxy run/sniff -annotations）；填了就用它覆盖内置标注"},
		{Key: "moli_bin", Label: "moli 路径", Help: "如 /usr/local/bin/moli；留空用 PATH 里的 moli"},
		{Key: "moli_wait_ms", Label: "等待毫秒", Help: "页面加载等待，默认 15000"},
		{Key: "ech_proxy", Label: "echproxy 出口地址", Help: "如 http://127.0.0.1:10090；留空直连（境外被封站需填）"},
		{Key: "ech_ca", Label: "echproxy CA 路径", Help: "如 ~/.local/share/echproxy/ca.pem；与 ech_proxy 连用"},
		{Key: "egress", Label: "出口映射", Help: egressHelp},
	}
	return
}

// DefaultTemplates 返回内置默认供应商定义（scrape / moli / api 三类）
func DefaultTemplates() []TemplateDef {
	fieldsCX, fieldsMoli, fieldsSearXNG, fieldsSearXNGMoli := defaultFields()
	return []TemplateDef{
		// —— 无头浏览器源（moli 专区）——
		{"baidu-moli", "baidu-moli", "百度 (Moli)", "", "https://www.baidu.com", "无头浏览器抓百度（百度 SERP 是 JS 渲染页，纯 HTTP 拿不到结果；需本机装 moli）", true, false, 0, "moli", fieldsMoli, false},
		{"bing-moli", "bing-moli", "Bing (Moli)", "", "https://www.bing.com", "无头浏览器抓 Bing（CLI 一次性 fetch，需本机装 moli；适合 plain HTTP 被挑战时）", true, false, 0, "moli", fieldsMoli, false},
		{"duckduckgo-moli", "duckduckgo-moli", "DuckDuckGo (Moli)", "", "https://duckduckgo.com", "无头浏览器抓 DDG HTML 结果页（d.js 已反爬，走 html 端点；需本机装 moli，境外走 mihomo 代理）", true, false, 0, "moli", fieldsMoli, false},
		{"searxng-moli", "searxng-moli", "SearXNG (Moli)", "", "https://priv.au", "无头浏览器抓 SearXNG HTML 结果页（经 echproxy 出口过 DoH+ECH+PoW；需本机装 moli 与 echproxy）", true, false, 3600000, "moli", fieldsSearXNGMoli, false},
		{"so360-moli", "so360-moli", "360搜索 (Moli)", "", "https://www.so.com", "无头浏览器抓 360 结果页（国内源直连；需本机装 moli）", true, false, 0, "moli", fieldsMoli, false},
		{"sogou-moli", "sogou-moli", "搜狗搜索 (Moli)", "", "https://www.sogou.com", "无头浏览器抓搜狗结果页（国内源直连；需本机装 moli）", true, false, 0, "moli", fieldsMoli, false},
		{"toutiao-moli", "toutiao-moli", "头条搜索 (Moli)", "", "https://www.toutiao.com", "无头浏览器抓头条结果页（国内源直连；需本机装 moli）", true, false, 0, "moli", fieldsMoli, false},
		{"shenma-moli", "shenma-moli", "神马搜索 (Moli)", "", "https://m.sm.cn", "无头浏览器抓神马结果页（国内源，夸克系；需本机装 moli）", true, false, 0, "moli", fieldsMoli, true},
		{"quark-moli", "quark-moli", "夸克搜索 (Moli)", "", "https://so.quark.cn", "无头浏览器抓夸克结果页（国内源，JS 渲染需等结果块；需本机装 moli）", true, false, 0, "moli", fieldsMoli, false},
		{"marginalia-moli", "marginalia-moli", "Marginalia (Moli)", "", "https://search.marginalia.nu", "无头浏览器抓 Marginalia 结果页（有等待墙；经 echproxy 或 mihomo 代理均可；需本机装 moli）", true, false, 0, "moli", fieldsMoli, true},
		// —— 抓取源（自己发 HTTP）——
		{"duckduckgo", "duckduckgo", "DuckDuckGo", "", "https://duckduckgo.com", "匿名 HTML 搜索（html 端点，免 key；d.js JSON 已反爬弃用）", true, false, 0, "scrape", nil, true},
		{"bing", "bing", "Bing", "", "https://www.bing.com", "Bing HTML 搜索，免 key", true, false, 0, "scrape", nil, true},
		// SearXNG 公共实例 429 频繁，冷却学 SearXNG 自身的 suspended_times：1 小时
		{"searxng", "searxng", "SearXNG", "", "https://searx.space", "元搜索：默认从 searx.space 聚合表拉实例，按每站标注自动选出口（长冷却 1h）", true, false, 3600000, "scrape", fieldsSearXNG, true},
		{"local", "local", "本地搜索库", "", "", "基于 bleve 倒排 + SQLite 的本地搜索历史库，只查不抓，不依赖外网", true, false, 0, "scrape", nil, false},
		// —— API 源（调搜索服务商）——
		{"firecrawl", "firecrawl", "Firecrawl", "", "https://firecrawl.dev", "keyless 免 key（每 IP 每日限额）", true, true, 0, "api", nil, false},
		{"tavily", "tavily", "Tavily", "", "https://tavily.com", "keyless 免 key / 有 key 1000 credits/月", true, true, 0, "api", nil, false},
		{"exa", "exa", "Exa", "", "https://exa.ai", "匿名 MCP 免 key / 有 key RESTful 语义搜索", true, true, 0, "api", nil, false},
		{"parallel", "parallel", "Parallel", "", "https://parallel.ai", "匿名 MCP 免 key，自带索引+长摘录", true, true, 0, "api", nil, false},
		{"brave", "brave", "Brave Search", "", "https://brave.com/search/api/", "独立索引，需 key 2000 次/月", false, false, 0, "api", nil, true},
		{"serper", "serper", "Serper", "", "https://serper.dev/", "Google 结果 JSON，需 key，注册送 2500 次", false, false, 0, "api", nil, true},
		{"diffbot", "diffbot", "Diffbot", "", "https://diffbot.com/pricing", "独立爬取索引，需 token 10000 credits/月", false, false, 0, "api", nil, true},
		{"google-pse", "google-pse", "Google PSE", "", "https://programmablesearchengine.google.com/", "Google 自定义搜索，需 key+cx", false, false, 0, "api", fieldsCX, true},
	}
}

// EnsureDefaultTemplates 首次启动时写入默认供应商模板。
// 已有模板会刷新 kind（如 scrape → moli 专区），新增模板自动补实例。
func EnsureDefaultTemplates(cfg *Config, cfgPath string) {
	changed := false
	for _, d := range DefaultTemplates() {
		if existing, ok := cfg.Templates[d.Name]; ok {
			// 已有模板：刷新 kind（如 baidu/bing/searxng-moli 从 scrape 升级到 moli 专区）
			if existing.Kind != d.SourceKind {
				existing.Kind = d.SourceKind
				changed = true
			}
			continue
		}
		cfg.Templates[d.Name] = &Template{
			Name: d.Name, Type: d.Kind, Label: d.Label, Upstream: d.Upstream,
			NoAuth: d.NoAuth, OptionalKey: d.Optional, KeyURL: d.KeyURL, Help: d.Help,
			Kind: d.SourceKind, CooldownMs: d.CooldownMs, Fields: d.Fields, Enabled: !d.DefaultDisabled,
		}
		cfg.Instances = append(cfg.Instances, &Instance{
			ID: d.Name + "-1", Template: d.Name, Name: d.Label, Enabled: true,
		})
		changed = true
	}
	if changed {
		if err := cfg.Save(cfgPath); err != nil {
			log.Printf("save default config: %v", err)
		}
	}
}
