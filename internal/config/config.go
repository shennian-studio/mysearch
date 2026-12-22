// Package config 定义 mysearch 的运行时配置：供应商模板、实例、代理池、网关、记忆层。
// 设计沿用 myrelay：templates（能力定义）+ instances（带 key/出口的实例）+ proxyPools（命名代理池）。
package config

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const DefaultPort = 8788

// ProxyPool 命名代理池（实例通过 proxyPool 引用）。
// 单节点用 proxyUrl；多节点用 proxies（自动选活：跳过最近失败的节点）。
type ProxyPool struct {
	ProxyURL string   `json:"proxyUrl"`
	Proxies  []string `json:"proxies,omitempty"` // 多节点出口 URL（自动选活，跳失败节点）
	Type     string   `json:"type,omitempty"`
	IsActive bool     `json:"isActive"`
	NoProxy  string   `json:"noProxy,omitempty"`
}

// nodeHealth 记录一个代理节点的健康状态（进程内，不序列化）。
// 某节点失败后标记失败时间，冷却期内不选它（选活的跳过）。
type nodeHealth struct {
	FailAt time.Time
}

// poolHealth 代理池的节点健康状态（进程内全局，按池名 + URL 标记）。
var poolHealth = struct {
	mu   sync.Mutex
	data map[string]map[string]nodeHealth // 池名 -> {节点URL -> 健康}
}{data: map[string]map[string]nodeHealth{}}

// MarkNodeFail 标记池内某节点失败（请求失败/被限流时调用）。
func MarkNodeFail(poolName, proxyURL string) {
	if poolName == "" || proxyURL == "" {
		return
	}
	poolHealth.mu.Lock()
	defer poolHealth.mu.Unlock()
	m := poolHealth.data[poolName]
	if m == nil {
		m = map[string]nodeHealth{}
		poolHealth.data[poolName] = m
	}
	m[proxyURL] = nodeHealth{FailAt: time.Now()}
}

// MarkNodeOK 标记池内某节点成功（清除失败标记）。
func MarkNodeOK(poolName, proxyURL string) {
	if poolName == "" || proxyURL == "" {
		return
	}
	poolHealth.mu.Lock()
	defer poolHealth.mu.Unlock()
	if m := poolHealth.data[poolName]; m != nil {
		delete(m, proxyURL)
	}
}

// nodeHealthy 判断节点是否健康（失败冷却期内不健康）。冷却默认 5 分钟。
func nodeHealthy(proxyURL string) bool {
	poolHealth.mu.Lock()
	defer poolHealth.mu.Unlock()
	// 任一池里该节点失败且在冷却期 → 不健康
	for _, m := range poolHealth.data {
		if h, ok := m[proxyURL]; ok && time.Since(h.FailAt) < 5*time.Minute {
			return false
		}
	}
	return true
}

// Instance 一个供应商实例：持有凭证与出口，引用一个 template。
type Instance struct {
	ID        string            `json:"id"`
	Template  string            `json:"template"`
	Name      string            `json:"name"`
	Enabled   bool              `json:"enabled"`
	APIKey    string            `json:"apiKey,omitempty"`
	Extra     map[string]string `json:"extra,omitempty"`
	ProxyPool string            `json:"proxyPool,omitempty"`
	Proxy     string            `json:"proxy,omitempty"`
	IPFamily  string            `json:"ipFamily,omitempty"`
	// SourceIP 绑定本机源地址（可选）。本机有多个 IPv6 时，用它给不同实例
	// 分配不同源 IP，使各自的匿名额度互相独立（myrelay 的 oz-v4/oz-v6 同思路）。
	SourceIP string `json:"sourceIP,omitempty"`
	NoProxy  string `json:"noProxy,omitempty"`
	Weight   int    `json:"weight,omitempty"`
}

// Field 面板上可编辑的实例字段
type Field struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Secret   bool     `json:"secret,omitempty"`
	Required bool     `json:"required,omitempty"`
	Help     string   `json:"help,omitempty"`
	Options  []string `json:"options,omitempty"`
}

// Template 供应商能力定义（= 一个搜索 provider）
type Template struct {
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	Upstream    string  `json:"upstream,omitempty"`
	Label       string  `json:"label,omitempty"`
	NoAuth      bool    `json:"noAuth,omitempty"`
	OptionalKey bool    `json:"optionalKey,omitempty"`
	KeyURL      string  `json:"keyUrl,omitempty"`
	Help        string  `json:"help,omitempty"`
	Fields      []Field `json:"fields,omitempty"`
	Enabled     bool    `json:"enabled"`
	// Kind 来源类型：scrape = 自己发 HTTP 抓取搜索引擎页；api = 调搜索服务商 API/MCP；moli = 无头浏览器（Moli）抓取（专区展示）
	Kind string `json:"kind,omitempty"`
	// CooldownMs 该供应商专属冷却时长（失败后的隔离时间）；0 = 用全局 cfg.CooldownMs
	// SearXNG 这类公共实例多的源设长一些（如 3600000 = 1h），普通源短一些
	CooldownMs int `json:"cooldownMs,omitempty"`
	// CaptchaCooldownMs 该模板命中反爬验证码时的冷却时长（毫秒）；0 = 用全局
	CaptchaCooldownMs int `json:"captchaCooldownMs,omitempty"`
	// CooldownStrategy 该模板的退避策略覆盖：fixed | linear | exponential；空 = 用全局
	CooldownStrategy string `json:"cooldownStrategy,omitempty"`
	// Models 保留与 myrelay 对齐的字段语义；搜索模板里代表"可用引擎/类别"
	Models []string `json:"models,omitempty"`
}

// MemoryConfig 记忆层配置
type MemoryConfig struct {
	DBPath     string `json:"dbPath"`
	MaxResults int    `json:"maxResults"`
	// 自动备份：BackupIntervalSec 秒执行一次 VACUUM INTO 快照到 data/backups/，
	// 0 表示不启用自动备份（仍可手动运行 mysearch-backup CLI）；BackupKeep 保留最近 N 份。
	BackupIntervalSec int `json:"backupIntervalSec"`
	BackupKeep        int `json:"backupKeep"`
	// 自动去重：DedupIntervalSec 秒执行一次按 content_hash 去重，保留最早一条，
	// 0 表示不启用自动去重（仍可手动通过 /api/lib/dedup 触发）。
	DedupIntervalSec int `json:"dedupIntervalSec"`
}

// LogConfig 日志配置
type LogConfig struct {
	Dir      string `json:"dir"`      // 日志目录（相对 config 所在目录，或绝对）
	Level    string `json:"level"`    // silent|error|warn|info|debug
	MaxBytes int64  `json:"maxBytes"` // 单文件轮转上限（字节；<=0 关闭轮转）
	Backups  int    `json:"backups"`  // 轮转保留份数（>0；默认 5）
}

// MihomoSyncConfig 代理池同步来源（持久化，供「重新同步」一键复用）
type MihomoSyncConfig struct {
	Mode      string `json:"mode"`      // local | file | url
	Path      string `json:"path"`      // file 模式：config.yaml 路径
	URL       string `json:"url"`       // url 模式：跨机拉 mihomo 配置（如 http://192.168.31.213:9090/config）
	Host      string `json:"host"`      // mihomo 所在主机（导出池 URL 用）
	Prefix    string `json:"prefix"`    // 池名前缀
	Overwrite bool   `json:"overwrite"` // 覆盖已存在的池
}

// MoliConfig 无头浏览器（Moli）配置。
type MoliConfig struct {
	Mode          string `json:"mode"`                    // cli（默认，一次性 moli fetch）| cdp（常驻 serve）
	Bin           string `json:"bin,omitempty"`           // cli: moli 可执行文件路径，默认 "moli"（走 PATH）
	URL           string `json:"url,omitempty"`           // cdp: CDP 地址，如 http://127.0.0.1:9222
	WaitMs        int    `json:"waitMs,omitempty"`        // 页面加载等待毫秒
	MaxConcurrent int    `json:"maxConcurrent,omitempty"` // 全局并发抓取上限（0=默认4；负值=不限制）
	// serve（cdp）模式：常驻浏览器生命周期与资源控制
	MaxTab        int    `json:"maxTab,omitempty"`        // tab 上限（0=默认8）；超限关最旧 tab
	MemoryLimitMb int    `json:"memoryLimitMb,omitempty"` // 进程 RSS 上限（0=默认1024MB）；超限重启 serve 回收
	CookieJar     string `json:"cookieJar,omitempty"`     // serve 优雅关闭时 cookie 落盘路径（--cookie-jar），空则不持久化
}

// WebFetchConfig webfetch 的域名级代理配置。
// 按 URL 域名决定抓取是否走代理：命中 ProxyDomains 用 Proxy；
// 未命中按 DefaultMode 兜底（proxy=也走代理，direct=直连）。
type WebFetchConfig struct {
	Proxy        string   `json:"proxy,omitempty"`        // 代理 URL（如 http://192.168.31.213:10020），空=无代理
	ProxyDomains []string `json:"proxyDomains,omitempty"` // 走代理的域名（后缀匹配，github.com 命中 *.github.com）
	DefaultMode  string   `json:"defaultMode,omitempty"`  // 兜底：proxy | direct（空=proxy）
}

// ProxyFor 返回 rawURL 应使用的代理 URL（空串 = 直连）。域名命中
// ProxyDomains 走 Proxy；未命中按 DefaultMode 兜底。
func (w *WebFetchConfig) ProxyFor(rawURL string) string {
	if w == nil || w.Proxy == "" {
		return "" // 未配置代理，一律直连
	}
	if w.matches(rawURL) {
		return w.Proxy
	}
	if w.DefaultMode == "direct" {
		return ""
	}
	return w.Proxy // 默认兜底走代理
}

// matches 判断 rawURL 主机名是否命中 ProxyDomains（后缀匹配）。
func (w *WebFetchConfig) matches(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, d := range w.ProxyDomains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// SearchConfig 检索算法配置（公开可配，无魔法）。
// Algorithm 从注册表选排序算法名："default"（内置）或 "lua"（运行时脚本，见 AlgorithmScript）。
// 加自定义内置算法 = 注册 Ranker 工厂 + 选名字。DecayTauDays/DecayWeight 控制衰减；
// Confidence 是置信度算法全部阈值。
type SearchConfig struct {
	Algorithm       string  `json:"algorithm"` // 排序算法名，默认 "default"
	AlgorithmScript string  `json:"algorithmScript"`
	DecayTauDays    float64 `json:"decayTauDays"`
	DecayWeight     float64 `json:"decayWeight"`
	// LibFirst 搜索库是否作为第一层缓存先查（默认 false）。
	// 默认关闭：库内结果过滤后常只剩 1-2 条，拿旧结果挡新结果反而比外网更差；
	// 库仍是独立历史档案，用 /api/lib 或 MCP lib_search 显式翻查。
	// 置 true 恢复"库优先"，但**是否采纳由 LibFirstPolicy 显式决定**，不是"有结果就用"。
	LibFirst *bool `json:"libFirst"`
	// LibFirstPolicy 库优先的采纳条件（libFirst=true 时生效）。
	// 引擎不内置"库里几条算够"的判断——这几个阈值全部由使用者按自己的库体量给。
	LibFirstPolicy LibFirstPolicy `json:"libFirstPolicy"`
	// ProviderTimeoutMs 单次外网源请求超时（毫秒）。实例 extra.timeout_ms 可覆盖；<=0 用默认 20000。
	ProviderTimeoutMs int `json:"providerTimeoutMs"`
	// MaxResults 客户端未指定结果数时的默认条数；MaxResultsCap 结果数上限钳制（防客户端拉爆）。0=用默认。
	MaxResults    int `json:"maxResults"`
	MaxResultsCap int `json:"maxResultsCap"`
	// RetryCount 单源失败后的重试次数；RetrySleepMs 两次尝试间的休眠（毫秒）。0=默认。
	RetryCount   int `json:"retryCount"`
	RetrySleepMs int `json:"retrySleepMs"`
	// BlockedDomains 垃圾域名块名单（host 或 ".子域"），命中即不入库不返回；空数组=关闭。
	BlockedDomains []string         `json:"blockedDomains"`
	Confidence     ConfidenceConfig `json:"confidence"`

	// MinResults 轮询策略下的"够数"阈值：某个源返回不足这么多条时，继续问下一个源并合并去重。
	// <=1 = 纯轮询（第一个有结果的源胜出，最省额度，默认）。
	MinResults int `json:"minResults"`
	// MaxProviders 单次查询最多问几个源（额度硬上限）。<=0 用默认 1（只问一个源）。
	// 设成 2-3 可在"够数"和"省额度"之间折中；聚合策略不受此限。
	MaxProviders int `json:"maxProviders"`

	// ---- 冷却/熔断（借鉴 searxng 的按原因分级挂起 + myrelay 的策略可配）----
	//
	// CooldownStrategy 退避策略：
	//   fixed       = base（固定）
	//   linear      = base*(1+N)（线性，N 为连续失败次数）
	//   exponential = base*2^N（指数）
	// CooldownMaxMs 冷却时长上限（毫秒），防止无限增长；<=0 用默认 1800000（30 分钟）。
	// CaptchaCooldownMs 命中反爬验证码/访问限制时的冷却时长（毫秒）；
	// 0=用 CooldownMs 的同策略。这类错误恢复慢，需要更长的隔离。
	CooldownStrategy  string `json:"cooldownStrategy"`
	CooldownMaxMs     int    `json:"cooldownMaxMs"`
	CaptchaCooldownMs int    `json:"captchaCooldownMs"`
	// EmptyResultIsFailure 空结果是否算失败（进冷却）。
	// 默认 true：被反爬拦截时供应商通常返回"成功但 0 条"，若不算失败则永不隔离，
	// 会一直敲同一个被封的引擎。
	EmptyResultIsFailure *bool `json:"emptyResultIsFailure"`
}

// LibFirstPolicy 库优先（libFirst=true）时的采纳条件。
//
// 为什么不写死"有结果就用"：库里命中多少条、够不够新、相关度多高，
// 取决于你自己的库体量和用途——小库（几百条）命中 1 条也可能是对的，
// 大库（几万条）命中 1 条基本说明这条查询没沉淀过。这些阈值只能你自己给。
//
// 判定顺序：先按 MinResults 看够不够，再按 MaxAgeDays 剔除过旧，
// 再按 MinScore 剔除低相关；都过完还剩 >= MinResults 条才采纳，否则落外网。
type LibFirstPolicy struct {
	// MinResults 采纳所需的最少条数。<=0 视为 1（至少有 1 条才算命中）。
	MinResults int `json:"minResults"`
	// MinScore 最低相关度（0-1）。<=0 不限制。
	MinScore float64 `json:"minScore"`
	// MaxAgeDays 最旧可接受的天数（按 created_at 算）。<=0 不限制（不看过期）。
	MaxAgeDays float64 `json:"maxAgeDays"`
	// MaxResults 采纳时最多返回几条；<=0 用调用方请求的 max。
	MaxResults int `json:"maxResults"`
}

// ConfidenceConfig 置信度算法公开阈值（0-100 封顶）。
type ConfidenceConfig struct {
	Base    int `json:"base"`    // 基线分
	Step8   int `json:"step8"`   // 结果数 >=8 加分
	Step4   int `json:"step4"`   // 结果数 >=4 加分
	Step2   int `json:"step2"`   // 结果数 >=2 加分
	Step1   int `json:"step1"`   // 结果数 ==1 加分
	Engine3 int `json:"engine3"` // 独立引擎数 >=3 加分
	Engine2 int `json:"engine2"` // 独立引擎数 >=2 加分
	Answer  int `json:"answer"`  // 带 answer/summary 加分
	Max     int `json:"max"`     // 上限
}

// Config 顶层配置
type Config struct {
	Bind string `json:"bind"`
	Port int    `json:"port"`
	// Token 单个访问令牌（Bearer）。与 Tokens 等价：配置了任一即启用鉴权。
	Token string `json:"token"`
	// Tokens 多个有效令牌（逗号分隔的字符串或数组均可）——用于轮换期新旧并存。
	// 环境变量 MYSEARCH_TOKEN（逗号分隔）优先于配置文件，避免明文落盘。
	Tokens []string `json:"tokens,omitempty"`
	// AllowUnauthenticated 显式允许无令牌访问（仅在 token 已配置时作为逃生舱：
	// 内网直连/反向代理已做认证的场景）。默认 false —— token 一旦配置即强制校验。
	AllowUnauthenticated bool   `json:"allowUnauthenticated,omitempty"`
	Default              string `json:"default"`
	// Strategy 搜索策略：round-robin / sticky = 轮询（串行问源，第一个有结果的源胜出，起点不同）；
	// aggregate = 聚合（查询全部启用源，合并去重，上限 MaxResults）。每种策略各有一套独立实现。
	Strategy string `json:"strategy"`
	// AggregateTimeoutMs 聚合策略的总时限（毫秒）：并发扇出全部启用源后，最多等这么久就返回已到的结果。
	// <=0 用默认 8000。聚合必须在时限内返回，不能无界等慢源。
	AggregateTimeoutMs int                   `json:"aggregateTimeoutMs"`
	CooldownMs         int                   `json:"cooldownMs"`
	CacheFill          bool                  `json:"cacheFill,omitempty"` // 外网搜索结果自动入库搜索库缓存
	Templates          map[string]*Template  `json:"templates"`
	Instances          []*Instance           `json:"instances"`
	ProxyPools         map[string]*ProxyPool `json:"proxyPools"`
	Memory             MemoryConfig          `json:"memory"`
	Search             SearchConfig          `json:"search"`
	Log                LogConfig             `json:"log"`
	MihomoSync         MihomoSyncConfig      `json:"mihomoSync"`
	Moli               MoliConfig            `json:"moli"`
	WebFetch           WebFetchConfig        `json:"webFetch"`
	RateLimit          RateLimitConfig       `json:"rateLimit"`
	mu                 sync.RWMutex
}

func DefaultConfig() *Config {
	return &Config{
		Bind: "0.0.0.0", Port: DefaultPort, Token: "",
		Default: "duckduckgo-moli", Strategy: "round-robin", AggregateTimeoutMs: 8000, CooldownMs: 30000, CacheFill: true,
		Templates:  map[string]*Template{},
		Instances:  []*Instance{},
		ProxyPools: map[string]*ProxyPool{},
		Memory: MemoryConfig{
			DBPath:            "search_lib.db",
			MaxResults:        10,
			BackupIntervalSec: 0, BackupKeep: 5,
		},
		Search: SearchConfig{
			Algorithm:         "default",
			DecayTauDays:      30,
			DecayWeight:       0.1,
			ProviderTimeoutMs: 20000,
			MaxResults:        5, // agent 适用性优先：默认一小把聚焦结果，质量>数量
			MaxResultsCap:     50,
			RetryCount:        1,
			RetrySleepMs:      500,
			BlockedDomains: []string{
				"decodo.com",      // 代理厂商 SEO 垃圾博客（蹭关键词）
				"statproxies.com", // 代理厂商 SEO 垃圾博客
			},
			Confidence: ConfidenceConfig{
				Base: 40, Step8: 30, Step4: 20, Step2: 10, Step1: 5,
				Engine3: 15, Engine2: 8, Answer: 10, Max: 100,
			},
		},
		Log: LogConfig{
			Dir: "data/logs", Level: "info", MaxBytes: 0, Backups: 5,
		},
		MihomoSync: MihomoSyncConfig{
			Mode: "local", Path: "/etc/mihomo/config.yaml",
			Host: "127.0.0.1", Prefix: "", Overwrite: false,
		},
		Moli: MoliConfig{
			Mode: "cli", Bin: "moli", URL: "http://127.0.0.1:9222", WaitMs: 15000,
			MaxTab: 8, MemoryLimitMb: 1024, CookieJar: "data/moli-cookies.txt",
		},
		WebFetch: WebFetchConfig{
			DefaultMode: "direct", // 兜底直连：仅 proxyDomains 名单走代理（国内站直连快，国外被墙站进名单）
		},
		RateLimit: RateLimitConfig{
			Enabled:               true,
			RequestsPerMinute:     120,
			Burst:                 20,
			WebfetchPerMinute:     10,
			WebfetchBurst:         3,
			MaxConcurrentSearch:   8,
			MaxConcurrentWebfetch: 2,
			ConcurrencyTimeoutMs:  5000,
			TrustProxyHeaders:     false,
			EntryTTLSec:           600,
		},
	}
}

// Load 从文件加载，缺失字段用默认值补齐
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(b, cfg); err != nil {
		return nil, err
	}
	if cfg.Templates == nil {
		cfg.Templates = map[string]*Template{}
	}
	if cfg.Instances == nil {
		cfg.Instances = []*Instance{}
	}
	if cfg.ProxyPools == nil {
		cfg.ProxyPools = map[string]*ProxyPool{}
	}
	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	if cfg.Bind == "" {
		cfg.Bind = "0.0.0.0"
	}
	if cfg.Memory.DBPath == "" {
		cfg.Memory.DBPath = "search_lib.db"
	}
	if cfg.Log.Dir == "" {
		cfg.Log.Dir = "data/logs"
	}
	if cfg.Log.Level == "" {
		cfg.Log.Level = "info"
	}
	if cfg.Log.Backups <= 0 {
		cfg.Log.Backups = 5
	}
	if cfg.MihomoSync.Mode == "" {
		cfg.MihomoSync.Mode = "local"
	}
	if cfg.MihomoSync.Path == "" {
		cfg.MihomoSync.Path = "/etc/mihomo/config.yaml"
	}
	if cfg.MihomoSync.Host == "" {
		cfg.MihomoSync.Host = "127.0.0.1"
	}
	if cfg.Moli.Mode == "" {
		cfg.Moli.Mode = "cli"
	}
	if cfg.Moli.Bin == "" {
		cfg.Moli.Bin = "moli"
	}
	if cfg.Moli.URL == "" {
		cfg.Moli.URL = "http://127.0.0.1:9222"
	}
	if cfg.Moli.WaitMs == 0 {
		cfg.Moli.WaitMs = 15000
	}
	if cfg.Moli.MaxConcurrent == 0 {
		cfg.Moli.MaxConcurrent = 4 // 默认并发上限；负值 = 不限制
	}
	// webfetch 兜底模式默认走代理（国内抓国外资料直连常失败）
	cfg.RateLimit.RateLimitDefaults()
	if cfg.WebFetch.DefaultMode == "" {
		cfg.WebFetch.DefaultMode = "direct"
	}
	if cfg.Memory.BackupKeep == 0 {
		cfg.Memory.BackupKeep = 5 // 默认保留最近 5 份自动备份
	}
	if cfg.Memory.DedupIntervalSec == 0 {
		cfg.Memory.DedupIntervalSec = 0 // 默认不启用自动去重，手动触发
	}
	// —— 顶层 / search 零值兜底（0=默认 的字段，json 缺失或被冲成 0 时恢复默认）——
	// 注意：bool 字段（CacheFill / Search.EmptyResultIsFailure）不在此兜底——
	// bool 无法区分"未设"与"故意 false"，json 缺失时 DefaultConfig 的初值已保留，
	// 显式 false 必须尊重（否则用户关闭会被重启翻转）。
	if cfg.Default == "" {
		cfg.Default = "duckduckgo"
	}
	if cfg.Strategy == "" {
		cfg.Strategy = "round-robin"
	}
	if cfg.AggregateTimeoutMs == 0 {
		cfg.AggregateTimeoutMs = 8000
	}
	if cfg.CooldownMs == 0 {
		cfg.CooldownMs = 30000
	}
	if cfg.Memory.MaxResults == 0 {
		cfg.Memory.MaxResults = 10
	}
	if cfg.Search.Algorithm == "" {
		cfg.Search.Algorithm = "default"
	}
	if cfg.Search.DecayTauDays == 0 {
		cfg.Search.DecayTauDays = 30
	}
	if cfg.Search.DecayWeight == 0 {
		cfg.Search.DecayWeight = 0.1
	}
	if cfg.Search.ProviderTimeoutMs == 0 {
		cfg.Search.ProviderTimeoutMs = 20000
	}
	if cfg.Search.MaxResults == 0 {
		cfg.Search.MaxResults = 5
	}
	if cfg.Search.MaxResultsCap == 0 {
		cfg.Search.MaxResultsCap = 50
	}
	if cfg.Search.RetryCount == 0 {
		cfg.Search.RetryCount = 1
	}
	if cfg.Search.RetrySleepMs == 0 {
		cfg.Search.RetrySleepMs = 500
	}
	// 够数阈值与单次查询源数上限：默认 1/1 = 纯轮询，一次只问一个源（最省额度）。
	if cfg.Search.MinResults == 0 {
		cfg.Search.MinResults = 1
	}
	if cfg.Search.MaxProviders == 0 {
		cfg.Search.MaxProviders = 1
	}
	scf := &cfg.Search.Confidence
	if scf.Base == 0 {
		scf.Base = 40
	}
	if scf.Step8 == 0 {
		scf.Step8 = 30
	}
	if scf.Step4 == 0 {
		scf.Step4 = 20
	}
	if scf.Step2 == 0 {
		scf.Step2 = 10
	}
	if scf.Step1 == 0 {
		scf.Step1 = 5
	}
	if scf.Engine3 == 0 {
		scf.Engine3 = 15
	}
	if scf.Engine2 == 0 {
		scf.Engine2 = 8
	}
	if scf.Answer == 0 {
		scf.Answer = 10
	}
	if scf.Max == 0 {
		scf.Max = 100
	}
	// 坏配置拒绝启动：校验不通过说明 config.json 被手改坏或含非法值，
	// 带病运行会悄悄丢功能，宁可启动时报错让人知道。
	if err := cfg.ValidateOrError(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) Save(path string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	// 原子写：先写临时文件再 rename，避免写一半崩溃留下损坏的配置。
	// 损坏的配置会让下次启动 Load 失败，服务起不来。
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Snapshot 返回当前配置的独立深拷贝（读锁内 json 往返）。
// 供"局部改、优先保留原值"的配置合并使用：
// GET 返回完整快照（不再手写白名单，避免漏字段）；
// POST 以快照为基底做 json.Unmarshal，只覆盖请求体里出现的字段，
// 缺失字段原样保留——从根上避免"部分字段回传被 Apply 冲成零值"。
func (c *Config) Snapshot() *Config {
	c.mu.RLock()
	defer c.mu.RUnlock()
	b, err := json.Marshal(c)
	if err != nil {
		// 纯数据 struct 不应序列化失败；兜底默认配置，绝不返回 nil
		return DefaultConfig()
	}
	var cp Config
	if err := json.Unmarshal(b, &cp); err != nil {
		return DefaultConfig()
	}
	cp.mu = sync.RWMutex{} // 独立实例，新锁（避免复制已锁状态）
	return &cp
}

// Apply 就地把一份新配置的运行时字段合并进当前配置。
// 必须就地改而不是替换指针：Gateway 持有同一个 *Config，
// 换指针会让网关继续读旧配置，改了冷却/实例也不生效。
func (c *Config) Apply(next *Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Bind = next.Bind
	c.Port = next.Port
	c.Token = next.Token
	c.Tokens = next.Tokens
	c.AllowUnauthenticated = next.AllowUnauthenticated
	c.Default = next.Default
	c.Strategy = next.Strategy
	c.AggregateTimeoutMs = next.AggregateTimeoutMs
	c.CooldownMs = next.CooldownMs
	c.Templates = next.Templates
	c.Instances = next.Instances
	c.ProxyPools = next.ProxyPools
	c.Memory = next.Memory
	c.Search = next.Search
	c.Log = next.Log
	c.MihomoSync = next.MihomoSync
	c.Moli = next.Moli
	c.RateLimit = next.RateLimit
	c.WebFetch = next.WebFetch
}

// SetTemplateCooldownMs 改某个模板的专属冷却时长（0 = 跟随全局）。
func (c *Config) SetTemplateCooldownMs(name string, ms int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	tpl, ok := c.Templates[name]
	if !ok {
		return false
	}
	tpl.CooldownMs = ms
	return true
}

func (c *Config) Template(name string) *Template {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.Templates[name]
}

func (c *Config) TemplateNames() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]string, 0, len(c.Templates))
	for n := range c.Templates {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (c *Config) InstancesFor(name string) []*Instance {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := []*Instance{}
	for _, i := range c.Instances {
		if i.Template == name && i.Enabled {
			out = append(out, i)
		}
	}
	return out
}

func (c *Config) Pool(name string) *ProxyPool {
	if name == "" {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ProxyPools[name]
}

// EgressOf 解析实例的出口参数（命名池优先，链路同 myrelay）。
// 多节点池（Proxies）自动选活：跳过最近失败的节点，优先用健康的。
func (c *Config) EgressOf(i *Instance) (proxy, noProxy, ipFamily, sourceIP string) {
	if i == nil {
		return "", "", "", ""
	}
	if p := c.Pool(i.ProxyPool); p != nil && p.IsActive {
		// 多节点：选活（跳过失败节点）
		if len(p.Proxies) > 0 {
			var fallback string
			for _, u := range p.Proxies {
				if strings.TrimSpace(u) == "" {
					continue
				}
				if fallback == "" {
					fallback = u // 保底：第一个非空
				}
				if nodeHealthy(u) {
					if isLocal(u) {
						return "", p.NoProxy, i.IPFamily, i.SourceIP
					}
					return u, p.NoProxy, i.IPFamily, i.SourceIP
				}
			}
			if fallback != "" && !isLocal(fallback) {
				return fallback, p.NoProxy, i.IPFamily, i.SourceIP
			}
			return "", p.NoProxy, i.IPFamily, i.SourceIP
		}
		// 单节点：原逻辑
		if p.ProxyURL != "" {
			if isLocal(p.ProxyURL) {
				return "", p.NoProxy, i.IPFamily, i.SourceIP
			}
			return p.ProxyURL, p.NoProxy, i.IPFamily, i.SourceIP
		}
		return "", p.NoProxy, i.IPFamily, i.SourceIP
	}
	if i.Proxy != "" {
		return i.Proxy, i.NoProxy, i.IPFamily, i.SourceIP
	}
	return "", i.NoProxy, i.IPFamily, i.SourceIP
}

// MemoryBackup 返回自动备份配置（intervalSec>0 表示启用；keep 保留最近 N 份）。
func (c *Config) MemoryBackup() (intervalSec, keep int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.Memory.BackupIntervalSec, c.Memory.BackupKeep
}

// MemoryDedup 返回自动去重配置（intervalSec>0 表示启用；单位秒）。
func (c *Config) MemoryDedup() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.Memory.DedupIntervalSec
}

func isLocal(u string) bool {
	s := strings.ToLower(strings.TrimSpace(u))
	return s == "" || strings.HasPrefix(s, "local:") || strings.HasPrefix(s, "本机")
}

var (
	cfgMu  sync.Mutex
	cfgCur *Config
)

// Set 记录全局配置（main 在 Load 后调用），供 moli.Fetch 等读取当前 mode/URL。
func Set(c *Config) {
	cfgMu.Lock()
	cfgCur = c
	cfgMu.Unlock()
}

// Get 返回全局配置；未设置时返回 nil（调用方需判空）。
func Get() *Config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return cfgCur
}
