// Package server 实现搜索网关 HTTP 端点 + 选路 + 记忆中间层。
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mysearch/internal/config"
	"mysearch/internal/moli"
	"mysearch/internal/monitor"
	"mysearch/internal/provider"
	"mysearch/internal/score"
	"mysearch/internal/search"
	"mysearch/internal/searchlib"
	"mysearch/internal/webfetch"
)

// libService 搜索库服务的最小能力（Gateway 依赖；接口化便于测试注入 fake）。
type libService interface {
	Search(query string, limit int) ([]searchlib.Item, error)
	ImportOutcome(outcome search.Outcome, provider string) (int, error)
	Store() libStore
}

// libStore 搜索库底层存储（SQLite + bleve）最小能力。
type libStore interface {
	Stats() (int64, error)
	DeleteByHash(contentHash string) error
	Dedup() (int64, error)
	DedupPreview() (int64, error)
	Purge(f searchlib.PurgeFilter, dryRun bool) (searchlib.PurgeResult, error)
	Vacuum() (int64, int64, error)
	Resync() (searchlib.ResyncResult, error)
	// 规则引擎：使用者自定义维护规则（引擎不内置任何"什么该清"的判断）
	ListRules() ([]searchlib.Rule, error)
	SaveRule(r searchlib.Rule) (searchlib.Rule, error)
	DeleteRule(name string) error
	SetRuleEnabled(name string, enabled bool) error
	PreviewRules(onlyEnabled bool) ([]searchlib.RulePreview, error)
	ApplyRule(name string, dryRun bool) (searchlib.PurgeResult, error)
	// 数据观察：只陈述分布与形状，不做判定
	Facets(o searchlib.FacetOpts) ([]searchlib.Facet, error)
	Shape() (searchlib.Shape, error)
	IndexStats() (uint64, []string, int64, error)
	IndexDict(field string) ([]string, error)
	IndexDoc(id string) (map[string]interface{}, error)
	JournalMode() string
	SetJournalMode(mode string) (string, error)
	SetRanker(r searchlib.Ranker)
}

// Gateway 搜索网关
type Gateway struct {
	cfg         *config.Config
	lib         libService
	monitor     *monitor.Monitor
	mu          sync.Mutex
	health      map[string]*healthEntry
	nextIndex   int
	nextIndexMu sync.Mutex
	lastGood    string       // sticky 策略：记住上次成功的源，优先从该源开始
	libHits     atomic.Int64 // searchlib 首层缓存命中数
	libMisses   atomic.Int64 // searchlib 首层缓存未命中数（落外网）
	// 健康/冷却持久化：重启后保留冷却与失败计数，被封引擎不因重启复活。
	healthPath    string      // 持久化文件；空=不持久化（测试）
	healthDirty   atomic.Bool // 有待写标记（防抖合并高频写）
	healthFlushMu sync.Mutex  // 防并发 flush
}

type healthEntry struct {
	CooldownUntil time.Time `json:"cooldown_until"`
	Fails         int       `json:"fails"`   // 连续失败次数（决定冷却放大）
	Success       int64     `json:"success"` // 累计成功
	Failure       int64     `json:"failure"` // 累计失败
	// HardCooldown 硬冷却（验证码/访问限制）：冷却期内不被兜底复活。
	// 参考 searxng 挂起语义——被验证码拦截的引擎在 suspend_time 内完全跳过，
	// 即使其他引擎都在冷却也不该提前敲它（否则每次敲都重置冷却，永不复原）。
	HardCooldown bool `json:"hard_cooldown"`
}

// Rate 健康值 0-100：按成功/失败平均算，无记录默认 100（新实例不歧视）
func (h *healthEntry) Rate() int {
	if h == nil || h.Success+h.Failure == 0 {
		return 100
	}
	r := int(h.Success * 100 / (h.Success + h.Failure))
	if r < 0 {
		r = 0
	}
	if r > 100 {
		r = 100
	}
	return r
}

// libServiceAdapter 把 *searchlib.LibService 适配成 libService（Store() 返回接口）。
type libServiceAdapter struct {
	*searchlib.LibService
}

func (a libServiceAdapter) Store() libStore { return a.LibService.Store() }

func NewGateway(cfg *config.Config, mon *monitor.Monitor, lib *searchlib.LibService) *Gateway {
	var ls libService
	if lib != nil {
		ls = libServiceAdapter{LibService: lib}
	}
	return &Gateway{
		cfg: cfg, monitor: mon, lib: ls,
		health: map[string]*healthEntry{},
	}
}

// Search 核心搜索：
//  1. 默认直接打外网源串行轮询（round-robin / sticky），第一个非空结果返回；
//     外网结果按 CacheFill 策略沉淀进搜索库（content_hash 去重 UPSERT，无自循环）。
//  2. 搜索库**不再作为首层缓存**（libFirst 默认 false，且线上未开启）：
//     旧结果挡新结果比外网更差；库只作独立历史档案，用 /api/lib 或 MCP lib_search 显式翻查。
//     仅当显式配置 search.libFirst=true 时才回到"库优先"（fresh=true 时跳过）。
//
// filterJunk 剔除命中 blockedDomains 的库条目（垃圾不进任何返回路径）。
// 读路径（lib 命中/本地/知识/搜索库页）都过一遍，保证前端只见干净结果。
func (g *Gateway) filterJunk(items []searchlib.Item) []searchlib.Item {
	blocked := g.cfg.Search.BlockedDomains
	if len(blocked) == 0 || len(items) == 0 {
		return items
	}
	out := items[:0]
	for _, it := range items {
		if !search.IsBlockedDomain(it.URL, blocked) {
			out = append(out, it)
		}
	}
	return out
}

func (g *Gateway) Search(query string, tmpl string, max int, fresh bool) (search.Outcome, error) {
	if max <= 0 {
		max = g.cfg.Search.MaxResults
		if max <= 0 {
			max = g.cfg.Memory.MaxResults
		}
	}
	// 结果数上限钳制：客户端不能无限拉爆（公开可配）
	if cap := g.cfg.Search.MaxResultsCap; cap > 0 && max > cap {
		max = cap
	}
	if max < 1 {
		max = 1
	}

	var out search.Outcome
	var err error

	// 搜索库优先（默认关闭，见 libFirst()）。开启后是否采纳由 LibFirstPolicy 显式决定，
	// 不是"有结果就用"——旧结果挡新结果比外网更差，而"几条算够"取决于你自己库的体量。
	if !fresh && g.lib != nil && g.libFirst() {
		items, err := g.lib.Search(query, max)
		if err == nil {
			items = g.filterJunk(items)
		}
		items = g.applyLibFirstPolicy(items)
		if err == nil && len(items) > 0 {
			g.libHits.Add(1)
			results := make([]search.Result, 0, len(items))
			for _, it := range items {
				results = append(results, it.ToResult(0))
			}
			out = search.Outcome{Results: results, Provider: "searchlib", FromLib: true}
			// 置信度由公开算法算（结果数/引擎数/answer），不写死
			out.Confidence = score.Rate(out, g.confParams())
		} else {
			g.libMisses.Add(1)
		}
	}

	// 如果搜索库无结果，去外网搜索
	if len(out.Results) == 0 {
		switch g.cfg.Strategy {
		case "aggregate":
			out, err = g.searchAggregate(query, tmpl, max)
		default:
			out, err = g.searchPoll(query, tmpl, max)
		}
		if err != nil {
			return search.Outcome{}, err
		}
	}

	// 统一去广告/垃圾/技术文档过滤：先剔除块名单域名，再剔除垃圾内容，技术文档优先排序
	out.Results = search.FilterBlocked(out.Results, g.cfg.Search.BlockedDomains)
	out.Results = search.FilterTechDoc(out.Results)

	return out, nil
}

// buildProviderFn provider 工厂（可替换，测试注入 fake，避免真实 provider）。
var buildProviderFn = provider.Build

// BuildRanker 由公开配置构建排序算法：default 内置 / lua 运行时脚本（失败回落内置）。
// main 启动与设置保存共用，保证"配置选算法"即时生效，无需重启。
func BuildRanker(sc config.SearchConfig) searchlib.Ranker {
	base := searchlib.LookupRanker(sc.Algorithm, searchlib.RankParams{
		DecayTauDays: sc.DecayTauDays,
		DecayWeight:  sc.DecayWeight,
	})
	if sc.Algorithm == "lua" {
		return searchlib.NewLuaRanker(sc.AlgorithmScript, base)
	}
	return base
}

// confParams 由配置构造置信度算法公开参数（无魔法，全部来自 config.Search.Confidence）。
func (g *Gateway) confParams() score.Params {
	c := g.cfg.Search.Confidence
	return score.Params{
		Base: c.Base, Step8: c.Step8, Step4: c.Step4, Step2: c.Step2, Step1: c.Step1,
		Engine3: c.Engine3, Engine2: c.Engine2, Answer: c.Answer, Max: c.Max,
	}
}

// pickStart 选源起点：sticky = 记住上次成功源优先；round-robin = 轮转。
func (g *Gateway) pickStart(templates []string) int {
	g.nextIndexMu.Lock()
	defer g.nextIndexMu.Unlock()
	if g.cfg.Strategy == "sticky" && g.lastGood != "" {
		for i, name := range templates {
			if name == g.lastGood {
				return i
			}
		}
	}
	start := g.nextIndex % len(templates)
	g.nextIndex++
	return start
}

// searchPoll 轮询策略：从 startIdx 起绕圈问源，够数就停。
//
// 默认（MinResults<=1, MaxProviders<=1）等价于"第一个有结果的源胜出"，
// 每次查询只消耗一个源的额度。调高 MinResults 时，源返回不足就继续问下一个，
// 把结果合并去重，直到够数或用完 MaxProviders（额度硬上限，按"问过的源数"计）。
func (g *Gateway) searchPoll(query, tmpl string, max int) (search.Outcome, error) {
	ctx := context.Background()
	templates := g.selectExternalTemplates(tmpl)
	if len(templates) == 0 {
		if tmpl != "" {
			return search.Outcome{}, g.externalTemplateError(tmpl)
		}
		return search.Outcome{}, fmt.Errorf("no enabled provider")
	}
	startIdx := g.pickStart(templates)
	ordered := make([]string, 0, len(templates))
	for i := 0; i < len(templates); i++ {
		ordered = append(ordered, templates[(startIdx+i)%len(templates)])
	}

	minResults := g.cfg.Search.MinResults
	if minResults <= 1 {
		minResults = 1
	}
	budget := g.cfg.Search.MaxProviders
	if budget <= 0 {
		budget = 1
	}
	if budget > len(ordered) {
		budget = len(ordered)
	}

	merged := make([]search.Result, 0, max)
	seen := make(map[string]struct{}, max)
	used := make([]string, 0, budget) // 实际贡献了结果的源
	asked := 0                        // 问过的源数（失败也算，额度已消耗）
	for _, name := range ordered {
		if asked >= budget || len(merged) >= minResults {
			break
		}
		asked++
		out, err := g.searchTemplate(ctx, name, query, max, nil)
		if err != nil {
			continue
		}
		// 垃圾域名过滤：命中块名单的结果不返回也不入库（公开可配）
		out.Results = search.FilterBlocked(out.Results, g.cfg.Search.BlockedDomains)
		if len(out.Results) == 0 {
			continue
		}
		// 沉淀到自建搜索库（外网源结果），可在设置页关闭
		if g.lib != nil && g.cfg.CacheFill {
			out.Query = query
			_, _ = g.lib.ImportOutcome(out, out.Provider)
		}
		// sticky 策略：记住最后成功的源
		g.nextIndexMu.Lock()
		g.lastGood = name
		g.nextIndexMu.Unlock()

		contributed := 0
		for _, r := range out.Results {
			if len(merged) >= max {
				break
			}
			key := r.URL
			if key == "" {
				key = r.Title
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, r)
			contributed++
		}
		if contributed > 0 {
			// 记录源自己上报的 Provider（而非模板名），保持与旧行为一致
			p := out.Provider
			if p == "" {
				p = name
			}
			used = append(used, p)
		}
	}

	if len(merged) == 0 {
		return search.Outcome{}, fmt.Errorf("no enabled provider returned results")
	}
	out := search.Outcome{Results: merged, Provider: "poll", Query: query}
	if len(used) == 1 {
		out.Provider = used[0]
	}
	out.Confidence = score.Rate(out, g.confParams())
	return out, nil
}

// searchAggregate 聚合策略：并发扇出全部启用源，按 URL 合并去重，上限 max。
//
// 与 searchPoll 完全独立的实现。三点必须保证：
//  1. 并发扇出：N 个源并行查，而不是串行（串行最坏 N×超时，会挂死请求）。
//  2. 总时限：最多 cfg.AggregateTimeoutMs 就返回已到的结果——不能 wg.Wait() 死等，
//     因为不认 ctx 的 provider 会拖到自己的超时（实测 88s），必须靠 select 兜底。
//  3. 无数据竞争：结果走带缓冲 channel（容量=源数），goroutine 只往 channel 写，
//     不共享切片；超时后仍在跑的 goroutine 往 buffer 写，永不阻塞，随 ctx 取消退出。
//
// 结果有界（≤max）。跨源 Score 不可比（各源归一化口径不同），所以只按源序合并、不重排。
// 总时限读配置 cfg.AggregateTimeoutMs（设置页可配），未设（<=0）用 defaultAggregateTimeoutMs。
const defaultAggregateTimeoutMs = 8000

func (g *Gateway) searchAggregate(query, tmpl string, max int) (search.Outcome, error) {
	templates := g.selectExternalTemplates(tmpl)
	if len(templates) == 0 {
		if tmpl != "" {
			return search.Outcome{}, g.externalTemplateError(tmpl)
		}
		return search.Outcome{}, fmt.Errorf("no enabled provider")
	}
	startIdx := g.pickStart(templates)

	timeoutMs := g.cfg.AggregateTimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = defaultAggregateTimeoutMs
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	type part struct {
		idx  int
		name string
		out  search.Outcome
		ok   bool
	}
	results := make(chan part, len(templates))
	for i := range templates {
		name := templates[(startIdx+i)%len(templates)]
		go func(idx int, n string) {
			out, err := g.searchTemplate(ctx, n, query, max, nil)
			if err != nil {
				results <- part{idx, n, search.Outcome{}, false} // 超时/失败：不贡献结果
				return
			}
			results <- part{idx, n, out, true}
		}(i, name)
	}

	// 收结果：全部收到 或 到 deadline（ctx.Done）就停止，不等慢源
	parts := make([]part, 0, len(templates))
	received := 0
	for received < len(templates) {
		select {
		case p := <-results:
			parts = append(parts, p)
			received++
		case <-ctx.Done():
			received = len(templates) // 到点：用已到的，不再等
		}
	}
	// 按源序（round-robin 起点）恢复确定性
	sort.Slice(parts, func(a, b int) bool { return parts[a].idx < parts[b].idx })

	// 合并去重：结果有界 ≤ max
	merged := make([]search.Result, 0, max)
	seen := make(map[string]struct{}, max)
	providers := []string{}
	for _, p := range parts {
		if !p.ok {
			continue
		}
		providers = append(providers, p.name)
		for _, r := range p.out.Results {
			if len(merged) >= max {
				break
			}
			key := r.URL
			if key == "" {
				key = r.Title
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, r)
		}
		if len(merged) >= max {
			break
		}
	}
	// 垃圾域名过滤：聚合结果同样不返回也不入库（公开可配）
	merged = search.FilterBlocked(merged, g.cfg.Search.BlockedDomains)
	if len(merged) == 0 {
		return search.Outcome{}, fmt.Errorf("no enabled provider returned results")
	}
	out := search.Outcome{Results: merged, Provider: "aggregate", Query: query}
	if len(providers) == 1 {
		out.Provider = providers[0]
	}
	if g.lib != nil && g.cfg.CacheFill {
		_, _ = g.lib.ImportOutcome(out, out.Provider)
	}
	out.Confidence = score.Rate(out, g.confParams())
	return out, nil
}

// WebFetch 按需抓正文：moli 渲染抓 HTML → 提取正文 → 返回。
// **不持久化**：正文不入库、不进搜索库，调用方即用即弃。
func (g *Gateway) WebFetch(rawURL string, waitMs int) (webfetch.Result, error) {
	bin := g.cfg.Moli.Bin
	if waitMs <= 0 {
		waitMs = g.cfg.Moli.WaitMs
	}
	o := moli.Opts{Wait: time.Duration(waitMs) * time.Millisecond}
	// 域名级代理：命中 proxyDomains 走代理；否则按 defaultMode 兜底（国内抓国外站直连常失败）
	o.Proxy = g.cfg.WebFetch.ProxyFor(rawURL)
	return webfetch.Extract(bin, rawURL, o)
}

// selectExternalTemplates 返回可用于外网选路的模板名列表。
// local 模板（Type=="local"）只查本地搜索库，不参与外网选路。
// externalTemplateError 说明指定模板为何不可用（供错误信息给出可操作提示）。
func (g *Gateway) externalTemplateError(tmpl string) error {
	// tmpl 可能是逗号分隔的源列表：逐项检查，报第一个出问题的那个，
	// 而不是把整个 "a,b" 当成一个不存在的模板名。
	for _, part := range strings.Split(tmpl, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		t := g.cfg.Template(name)
		switch {
		case t == nil:
			return fmt.Errorf("unknown template: %q（可用: %s）", name, strings.Join(g.cfg.TemplateNames(), ", "))
		case !t.Enabled:
			return fmt.Errorf("template %q is disabled", name)
		case t.Type == "local":
			return fmt.Errorf("template %q is local search library (not an external provider)", name)
		}
	}
	return nil
}

func (g *Gateway) selectExternalTemplates(tmpl string) []string {
	allEnabled := []string{}
	for name, t := range g.cfg.Templates {
		if t.Enabled && t.Type != "local" {
			allEnabled = append(allEnabled, name)
		}
	}
	sort.Strings(allEnabled)

	if tmpl != "" {
		// 支持逗号分隔的源列表（灵活组合）：provider="tavily,exa" 只问这两个源，
		// 不碰其他额度。任一源不存在/未启用 → 整体返回 nil（明确报错，
		// 不静默丢掉调用方点名的源）。
		names := make([]string, 0, 2)
		seen := map[string]struct{}{}
		for _, part := range strings.Split(tmpl, ",") {
			name := strings.TrimSpace(part)
			if name == "" {
				continue
			}
			t := g.cfg.Template(name)
			switch {
			case t == nil:
				// 指定了不存在的模板 → 明确报错（不静默换成别的源：
				// 调用方以为在搜 A，实际搜了 B，是最难查的一类问题）
				return nil
			case !t.Enabled:
				return nil
			case t.Type == "local":
				// local 是本地搜索库，不走外网轮询
				return nil
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			names = append(names, name)
		}
		if len(names) == 0 {
			return nil
		}
		return names
	}
	return allEnabled
}

// selectTemplates 已废弃，保留供旧测试/调用方兼容，等价于 selectExternalTemplates。
func (g *Gateway) selectTemplates(tmpl string) []string {
	return g.selectExternalTemplates(tmpl)
}

func (g *Gateway) searchTemplate(ctx context.Context, name, query string, max int, extra map[string]string) (search.Outcome, error) {
	tpl := g.cfg.Template(name)
	if tpl == nil {
		return search.Outcome{}, fmt.Errorf("unknown template: %s", name)
	}
	insts := g.cfg.InstancesFor(name)
	if len(insts) == 0 {
		return search.Outcome{}, fmt.Errorf("no enabled instance for %s", name)
	}
	// 选实例：先过滤冷却中的，再按健康值（成功/失败平均）降序——健康优先，无状态无 sticky
	inst := g.pickHealthy(insts)
	if inst == nil {
		// 全部实例硬冷却（验证码/访问限制）：挂起期间完全跳过（searxng 语义），
		// 不复活必被再次拦截的实例。返回明确的不可用错误。
		return search.Outcome{}, fmt.Errorf("%s: 全部实例处于验证码/访问限制冷却", name)
	}

	// 本地搜索库：直接查 search_lib（bleve 倒排 + SQLite），不走网络，不做冷却/健康分
	if tpl.Type == "local" {
		return g.searchLocal(query, max)
	}

	p, err := buildProviderFn(tpl, inst)
	if err != nil {
		return search.Outcome{}, err
	}
	proxy, noProxy, ipFamily, sourceIP := g.cfg.EgressOf(inst)
	// 超时配置：实例 extra 中的 timeout_ms > 0 优先，否则用公开配置 providerTimeoutMs（默认 20s）
	timeoutMs := g.cfg.Search.ProviderTimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = 20000
	}
	if v := inst.Extra["timeout_ms"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			timeoutMs = n
		}
	}
	// 无头浏览器（Moli CDP）参数：实例 extra + 请求 extra 合并，未配则回落全局 moli 配置
	sctxExtra := map[string]string{}
	for k, v := range inst.Extra {
		sctxExtra[k] = v
	}
	for k, v := range extra {
		sctxExtra[k] = v
	}
	if sctxExtra["moli_bin"] == "" && g.cfg.Moli.Bin != "" {
		sctxExtra["moli_bin"] = g.cfg.Moli.Bin
	}
	if sctxExtra["moli_url"] == "" && g.cfg.Moli.URL != "" {
		sctxExtra["moli_url"] = g.cfg.Moli.URL
	}
	if sctxExtra["moli_wait_ms"] == "" && g.cfg.Moli.WaitMs > 0 {
		sctxExtra["moli_wait_ms"] = strconv.Itoa(g.cfg.Moli.WaitMs)
	}
	sctx := search.Ctx{
		Ctx: ctx, Egress: search.Egress{Proxy: proxy, NoProxy: noProxy, IPFamily: ipFamily, SourceIP: sourceIP},
		APIKey: inst.APIKey, Extra: sctxExtra, TimeoutMs: timeoutMs,
	}
	// 搜索与重试：公开配置重试次数 + 重试前休眠（避免雪崩、抗源抖动）
	retries := g.cfg.Search.RetryCount
	if retries < 0 {
		retries = 0
	}
	retrySleep := time.Duration(g.cfg.Search.RetrySleepMs) * time.Millisecond
	if retrySleep < 0 {
		retrySleep = 0
	}
	var out search.Outcome
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 && retrySleep > 0 {
			time.Sleep(retrySleep)
		}
		out, err = p.Search(query, max, sctx)
		if err == nil {
			break
		}
	}
	if err != nil {
		// 多节点池：失败标记该节点（选活跳过），下次请求换节点
		config.MarkNodeFail(inst.ProxyPool, proxy)
		g.markFail(inst.ID, name, classifyErr(err))
		if g.monitor != nil {
			g.monitor.Record(502, name)
		}
		return search.Outcome{}, err
	}
	// 空结果先判定（在被反爬拦截时，供应商常返回"成功但 0 条"，不算成功，
	// 否则失败计数清零、永不冷却，会一直敲同一个被封的引擎）。
	if len(out.Results) == 0 {
		if g.emptyResultIsFailure() {
			config.MarkNodeFail(inst.ProxyPool, proxy)
			g.markFail(inst.ID, name, "empty")
			if g.monitor != nil {
				g.monitor.Record(502, name)
			}
		} else {
			config.MarkNodeOK(inst.ProxyPool, proxy)
			g.markOk(inst.ID)
			if g.monitor != nil {
				g.monitor.Record(200, name)
			}
		}
		return search.Outcome{}, fmt.Errorf("%s: empty results", name)
	}
	config.MarkNodeOK(inst.ProxyPool, proxy)
	g.markOk(inst.ID)
	if g.monitor != nil {
		g.monitor.Record(200, name)
	}
	return out, nil
}

// searchLocal 查询本地搜索库（倒排检索），返回历史搜索结果。
func (g *Gateway) searchLocal(query string, max int) (search.Outcome, error) {
	if g.lib == nil {
		return search.Outcome{}, fmt.Errorf("local: searchlib not enabled")
	}
	items, err := g.lib.Search(query, max)
	if err != nil {
		return search.Outcome{}, fmt.Errorf("local: %v", err)
	}
	items = g.filterJunk(items)
	if len(items) == 0 {
		return search.Outcome{}, fmt.Errorf("local: no results")
	}
	results := make([]search.Result, 0, len(items))
	for _, it := range items {
		results = append(results, it.ToResult(0))
		if len(results) >= max {
			break
		}
	}
	return search.Outcome{Results: results, Provider: "local"}, nil
}

// pickHealthy 选实例：过滤冷却，按健康值降序，健康值相同时按累计请求少者优先（均匀分摊）
func (g *Gateway) pickHealthy(insts []*config.Instance) *config.Instance {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	var best *config.Instance
	bestRate := -1
	bestTotal := int64(1 << 62)
	for _, i := range insts {
		h := g.health[i.ID]
		if h != nil && h.CooldownUntil.After(now) {
			continue // 冷却中，跳过
		}
		rate := 100
		total := int64(0)
		if h != nil {
			rate = h.Rate()
			total = h.Success + h.Failure
		}
		if rate > bestRate || (rate == bestRate && total < bestTotal) {
			best, bestRate, bestTotal = i, rate, total
		}
	}
	if best == nil {
		// 全在冷却 → 兜底选冷却最早结束的那个，避免完全不可用。
		// 硬冷却（验证码/访问限制）的实例除外：searxng 语义下它们应完整挂起，
		// 提前敲只会每次重置冷却，永不恢复。
		var soonest time.Time
		for _, i := range insts {
			h := g.health[i.ID]
			if h == nil {
				return i
			}
			if h.HardCooldown {
				continue
			}
			if soonest.IsZero() || h.CooldownUntil.Before(soonest) {
				soonest, best = h.CooldownUntil, i
			}
		}
	}
	// best 可能为 nil：全部实例硬冷却（验证码）且无可用替代——调用方应
	// 视为"该模板当前不可用"，而不是复活一个必被再次拦截的实例。
	return best
}

// markFail 记录一次失败并按退避策略计算隔离时长（借鉴 searxng 按原因分级挂起
// + myrelay 的策略可配/封顶）。reason 区分失败类型：
//   - "captcha"：反爬验证码/访问限制。按固定时长隔离（不放大），
//     对应 searxng 的 SearxEngineCaptchaException（验证码 → 单独 suspend_time）。
//   - 其他（"error"/"empty"）：普通失败。按 strategy 退避（fixed/linear/exponential），
//     封顶 CooldownMaxMs，次数越多冷却越久。
func (g *Gateway) markFail(id, template, reason string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.health[id]
	if h == nil {
		h = &healthEntry{}
		g.health[id] = h
	}
	h.Fails++
	h.Failure++

	isCaptcha := reason == "captcha"
	h.HardCooldown = isCaptcha
	base, strategy, maxMs := g.cooldownParams(template, isCaptcha)
	dur := computeCooldown(base, strategy, maxMs, h.Fails)
	h.CooldownUntil = time.Now().Add(dur)
	g.markDirty()
}

// cooldownParams 解析该失败应使用的（基础时长, 策略, 上限）。
//
// 验证码类：固定时长，优先模板 CaptchaCooldownMs，否则全局 CaptchaCooldownMs，
// 默认 1 小时（searxng settings.yml 的 SearxEngineCaptcha=3600s）。
// 普通类：模板 CooldownMs 覆盖全局 CooldownMs；策略模板覆盖全局（默认 linear）；
// 上限 CooldownMaxMs（默认 30 分钟）。
func (g *Gateway) cooldownParams(template string, isCaptcha bool) (base time.Duration, strategy string, maxMs int) {
	if isCaptcha {
		base = time.Duration(g.cfg.Search.CaptchaCooldownMs) * time.Millisecond
		if base <= 0 {
			base = time.Hour
		}
		if tpl := g.cfg.Template(template); tpl != nil && tpl.CaptchaCooldownMs > 0 {
			base = time.Duration(tpl.CaptchaCooldownMs) * time.Millisecond
		}
		return base, strategyFixed, 0
	}
	base = time.Duration(g.cfg.CooldownMs) * time.Millisecond
	if base <= 0 {
		base = 30 * time.Second
	}
	strategy = g.cfg.Search.CooldownStrategy
	if strategy == "" {
		strategy = strategyLinear
	}
	maxMs = g.cfg.Search.CooldownMaxMs
	if maxMs <= 0 {
		maxMs = 1800000 // 30 分钟
	}
	if tpl := g.cfg.Template(template); tpl != nil {
		if tpl.CooldownMs > 0 {
			base = time.Duration(tpl.CooldownMs) * time.Millisecond
		}
		if tpl.CooldownStrategy != "" {
			strategy = tpl.CooldownStrategy
		}
	}
	return base, strategy, maxMs
}

// 退避策略常量（对应 myrelay 的 cooldownStrategy）。
const (
	strategyFixed       = "fixed"
	strategyLinear      = "linear"
	strategyExponential = "exponential"
)

// computeCooldown 按策略计算本次冷却时长并封顶。
//   - fixed       = base
//   - linear      = base*(1+N)（N=连续失败次数）
//   - exponential = base*2^N
//
// maxMs>0 时封顶（防无限增长，对应 myrelay cooldownMaxMs / searxng max_ban_time_on_fail）。
func computeCooldown(base time.Duration, strategy string, maxMs, fails int) time.Duration {
	ms := float64(base.Milliseconds())
	switch strategy {
	case strategyFixed:
		// ms 不变
	case strategyExponential:
		ms *= math.Pow(2, float64(fails))
	default: // linear
		ms *= 1 + float64(fails)
	}
	if maxMs > 0 && ms > float64(maxMs) {
		ms = float64(maxMs)
	}
	return time.Duration(ms) * time.Millisecond
}

// classifyErr 把 provider 返回的错误分类为冷却原因。
// 验证码/访问限制类 → "captcha"（长隔离）；其余 → "error"。
func classifyErr(err error) string {
	if err == nil {
		return "error"
	}
	if errors.Is(err, moli.ErrCaptcha) {
		return "captcha"
	}
	s := strings.ToLower(err.Error())
	for _, kw := range []string{"captcha", "antispider", "access denied", "too many request", "rate limit", "访问异常", "验证码", "429"} {
		if strings.Contains(s, kw) {
			return "captcha"
		}
	}
	return "error"
}

// emptyResultIsFailure 空结果是否算失败（默认 true）。被反爬拦截时供应商常返回
// "成功但 0 条"，若不算失败则永不冷却，会一直敲同一个被封的引擎。
func (g *Gateway) emptyResultIsFailure() bool {
	if g.cfg.Search.EmptyResultIsFailure != nil {
		return *g.cfg.Search.EmptyResultIsFailure
	}
	return true
}

// libFirst 搜索库是否作为第一层缓存先查（默认 false）。
// 库内结果过滤后常只剩 1-2 条，拿旧结果挡新结果反而更差；
// 拆开后库仍是独立历史档案，用 /api/lib 显式翻查。
func (g *Gateway) libFirst() bool {
	if g.cfg.Search.LibFirst != nil {
		return *g.cfg.Search.LibFirst
	}
	return false
}

// applyLibFirstPolicy 按 LibFirstPolicy 判定库结果是否够格替代外网。
//
// 引擎不内置"库里几条算够"：阈值全部来自配置，使用者按自己库的体量给。
// 任何一步不达标都返回 nil → 落外网，宁可多打一次外网也不拿 1 条旧结果糊弄。
//  1. MaxAgeDays：剔除过旧条目（按 created_at）
//  2. MinScore：剔除低相关度
//  3. MinResults：剩余不足则整体不采纳
//  4. MaxResults：采纳时截断
func (g *Gateway) applyLibFirstPolicy(items []searchlib.Item) []searchlib.Item {
	if len(items) == 0 {
		return nil
	}
	p := g.cfg.Search.LibFirstPolicy
	now := searchlib.NowMilli()

	kept := make([]searchlib.Item, 0, len(items))
	for _, it := range items {
		if p.MaxAgeDays > 0 && it.CreatedAt > 0 {
			ageDays := float64(now-it.CreatedAt) / (24.0 * 3600.0 * 1000.0)
			if ageDays > p.MaxAgeDays {
				continue
			}
		}
		if p.MinScore > 0 && it.Score < p.MinScore {
			continue
		}
		kept = append(kept, it)
	}

	minResults := p.MinResults
	if minResults <= 0 {
		minResults = 1
	}
	if len(kept) < minResults {
		return nil
	}
	if p.MaxResults > 0 && len(kept) > p.MaxResults {
		kept = kept[:p.MaxResults]
	}
	return kept
}

func (g *Gateway) markOk(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.health[id]
	if h == nil {
		h = &healthEntry{}
		g.health[id] = h
	}
	h.Success++
	h.Fails = 0
	h.CooldownUntil = time.Time{}
	h.HardCooldown = false
	g.markDirty()
}

// SetHealthPath 设置健康/冷却持久化文件路径（空=不持久化，测试环境）。
func (g *Gateway) SetHealthPath(path string) {
	g.healthPath = path
}

// LoadHealth 启动时恢复健康/冷却：重启后保留冷却与失败计数，
// 被封引擎不因重启复活（冷却未到期则继续挂起）。已过期的冷却清除，
// 累计成功/失败计数保留。
func (g *Gateway) LoadHealth() {
	if g.healthPath == "" {
		return
	}
	b, err := os.ReadFile(g.healthPath)
	if err != nil {
		return // 无文件或读失败：正常启动，空健康
	}
	var m map[string]*healthEntry
	if err := json.Unmarshal(b, &m); err != nil {
		return // 损坏文件：忽略，不阻塞启动
	}
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, h := range m {
		if h == nil {
			continue
		}
		if h.CooldownUntil.Before(now) {
			// 冷却已过：清除挂起，保留计数（下次失败从累计继续放大）
			h.CooldownUntil = time.Time{}
			h.HardCooldown = false
		}
		g.health[id] = h
	}
}

// markDirty 标记健康有变化并防抖落盘（2s 合并高频写）。
func (g *Gateway) markDirty() {
	if g.healthPath == "" {
		return
	}
	if g.healthDirty.CompareAndSwap(false, true) {
		go func() {
			time.Sleep(2 * time.Second)
			g.flushHealth()
		}()
	}
}

// flushHealth 原子写健康快照到磁盘。
func (g *Gateway) flushHealth() {
	g.healthFlushMu.Lock()
	defer g.healthFlushMu.Unlock()
	path := g.healthPath
	if path == "" {
		g.healthDirty.Store(false)
		return
	}
	g.mu.Lock()
	b, err := json.Marshal(g.health)
	g.mu.Unlock()
	if err != nil {
		g.healthDirty.Store(false)
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		g.healthDirty.Store(false)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		g.healthDirty.Store(false)
		return
	}
	g.healthDirty.Store(false)
}

// MonitorOverview / StatusBlocks / ProviderStats / Memory —— 面板监控数据
func (g *Gateway) MonitorOverview() monitor.Overview {
	if g.monitor == nil {
		return monitor.Overview{}
	}
	return g.monitor.Overview()
}
func (g *Gateway) MonitorBlocks() []monitor.StatusBlock {
	if g.monitor == nil {
		return []monitor.StatusBlock{}
	}
	return g.monitor.StatusBlocks()
}
func (g *Gateway) MonitorProviders() []monitor.ProviderStat {
	if g.monitor == nil {
		return []monitor.ProviderStat{}
	}
	return g.monitor.ProviderStats()
}
func (g *Gateway) MonitorMemory() monitor.MemInfo {
	if g.monitor == nil {
		return monitor.MemInfo{}
	}
	return g.monitor.Memory()
}
func (g *Gateway) MonitorMemHistory() []monitor.MemSample {
	if g.monitor == nil {
		return []monitor.MemSample{}
	}
	return g.monitor.MemoryHistory()
}

// MemoryCount 记忆条数（search_lib 总条数）。
func (g *Gateway) MemoryCount() (int64, error) {
	if g.lib == nil {
		return 0, nil
	}
	return g.lib.Store().Stats()
}

// KnowledgeSearch 只查本地搜索库（倒排检索 + 取回完整结果）。
func (g *Gateway) KnowledgeSearch(query string) (map[string]any, error) {
	if g.lib == nil {
		return map[string]any{"results": []any{}, "note": "searchlib not enabled"}, nil
	}
	items, err := g.lib.Search(query, 20)
	if err != nil {
		return nil, err
	}
	items = g.filterJunk(items)
	results := []map[string]any{}
	for _, it := range items {
		r := it.ToResult(0)
		results = append(results, map[string]any{
			"id": it.ContentHash, "confidence": int(it.Score * 100),
			"results": []search.Result{r}, "provider": it.CiteProvider,
		})
	}
	count, _ := g.lib.Store().Stats()
	return map[string]any{"results": results, "total": count, "query": query}, nil
}

// Status 面板状态
func (g *Gateway) Status() map[string]any {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := map[string]any{}
	for id, e := range g.health {
		h[id] = map[string]any{
			"fails": e.Fails, "success": e.Success, "failure": e.Failure,
			"rate": e.Rate(), "cooldown": e.CooldownUntil.After(time.Now()),
			"cooldown_left_ms": max64(0, time.Until(e.CooldownUntil).Milliseconds()),
		}
	}
	return map[string]any{"health": h, "templates": len(g.cfg.Templates), "instances": len(g.cfg.Instances)}
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// ImportItem 侧载入库的单条数据：一条查询 + 一组已归一化的结果。
type ImportItem struct {
	Query      string          `json:"query"`
	Provider   string          `json:"provider"`
	Results    []search.Result `json:"results"`
	Raw        map[string]any  `json:"raw,omitempty"`
	Confidence int             `json:"confidence,omitempty"`
}

// Import 批量侧载搜索结果到本地库（只追加不覆盖，同一查询可多次入库）。
// 返回实际写入条数。查询为空或结果为空的项会跳过。
func (g *Gateway) Import(items []ImportItem) (int, error) {
	if g.lib == nil {
		return 0, fmt.Errorf("searchlib not enabled")
	}
	n := 0
	for _, it := range items {
		if strings.TrimSpace(it.Query) == "" || len(it.Results) == 0 {
			continue
		}
		out := search.Outcome{Results: it.Results, Provider: it.Provider, Query: it.Query}
		count, err := g.lib.ImportOutcome(out, it.Provider)
		if err != nil {
			continue
		}
		n += count
	}
	return n, nil
}

// LibStats 返回 searchlib 首层缓存命中/未命中数（用于运行状态页命中率）。
func (g *Gateway) LibStats() (hits, misses int64) {
	return g.libHits.Load(), g.libMisses.Load()
}

// LibSearch 搜索搜索库（不碰上游），返回归一化结果。
func (g *Gateway) LibSearch(query string, max int) ([]search.Result, error) {
	if g.lib == nil {
		return nil, fmt.Errorf("searchlib not enabled")
	}
	items, err := g.lib.Search(query, max)
	if err != nil {
		return nil, err
	}
	items = g.filterJunk(items)
	results := make([]search.Result, 0, len(items))
	for _, it := range items {
		results = append(results, it.ToResult(0))
	}
	return results, nil
}

// LibImport 批量侧载搜索结果到搜索库（只追加不覆盖，按 content_hash 去重）。
// 返回实际写入条数。
func (g *Gateway) LibImport(query, provider string, results []search.Result, raw map[string]any, confidence int) (int, error) {
	if g.lib == nil {
		return 0, fmt.Errorf("searchlib not enabled")
	}
	if strings.TrimSpace(query) == "" || len(results) == 0 {
		return 0, nil
	}
	out := search.Outcome{Results: results, Provider: provider, Query: query}
	return g.lib.ImportOutcome(out, provider)
}

// DeleteLibItem 按 content_hash 从搜索库删除一条。
func (g *Gateway) DeleteLibItem(contentHash string) error {
	if g.lib == nil {
		return fmt.Errorf("searchlib not enabled")
	}
	if strings.TrimSpace(contentHash) == "" {
		return fmt.Errorf("content_hash empty")
	}
	return g.lib.Store().DeleteByHash(contentHash)
}

// DedupLib 后台去重：按 content_hash 聚合，保留最早一条，删除其余重复行。
// 返回删除的行数。不自动调用，仅供手动触发。
func (g *Gateway) DedupLib() (int64, error) {
	if g.lib == nil {
		return 0, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().Dedup()
}

// DedupLibPreview 预览去重会删多少行，不实际删除。
func (g *Gateway) DedupLibPreview() (int64, error) {
	if g.lib == nil {
		return 0, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().DedupPreview()
}

// PurgeLib 按条件批量清理搜索库。dryRun=true 时只统计不删除。
func (g *Gateway) PurgeLib(f searchlib.PurgeFilter, dryRun bool) (searchlib.PurgeResult, error) {
	if g.lib == nil {
		return searchlib.PurgeResult{}, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().Purge(f, dryRun)
}

// VacuumLib 回收搜索库已删除数据占用的磁盘空间。
func (g *Gateway) VacuumLib() (int64, int64, error) {
	if g.lib == nil {
		return 0, 0, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().Vacuum()
}

// ResyncLib 对账 bleve 索引与 SQLite 元数据。
// 注意：这会补建缺失文档，等于重建，是分钟级操作（实测 8363 行约 265 秒）。
// 只有使用者显式调用（CLI `lib resync` / POST /api/lib/resync）才会走到这里，启动流程不走。
func (g *Gateway) ResyncLib() (searchlib.ResyncResult, error) {
	if g.lib == nil {
		return searchlib.ResyncResult{}, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().Resync()
}

// ---------- 规则引擎 ----------
//
// 引擎不内置任何"什么算该清理"的判断：规则全部由使用者自己写、自己命名、
// 自己开关。同一份数据，有人想清、有人想留，引擎不替任何人选。

// LibRules 列出全部规则。
func (g *Gateway) LibRules() ([]searchlib.Rule, error) {
	if g.lib == nil {
		return nil, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().ListRules()
}

// SaveLibRule 新建或同名覆盖一条规则。
func (g *Gateway) SaveLibRule(r searchlib.Rule) (searchlib.Rule, error) {
	if g.lib == nil {
		return r, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().SaveRule(r)
}

// DeleteLibRule 删除一条规则（只删规则，不动数据）。
func (g *Gateway) DeleteLibRule(name string) error {
	if g.lib == nil {
		return fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().DeleteRule(name)
}

// SetLibRuleEnabled 开关一条规则。
func (g *Gateway) SetLibRuleEnabled(name string, enabled bool) error {
	if g.lib == nil {
		return fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().SetRuleEnabled(name, enabled)
}

// PreviewLibRules 预演规则命中情况，绝不删除。
func (g *Gateway) PreviewLibRules(onlyEnabled bool) ([]searchlib.RulePreview, error) {
	if g.lib == nil {
		return nil, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().PreviewRules(onlyEnabled)
}

// ApplyLibRule 执行一条规则（dryRun=true 只预览）。
func (g *Gateway) ApplyLibRule(name string, dryRun bool) (searchlib.PurgeResult, error) {
	if g.lib == nil {
		return searchlib.PurgeResult{}, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().ApplyRule(name, dryRun)
}

// ---------- 数据观察 ----------

// LibFacets 返回各维度的取值分布（只陈述事实，不做判定）。
func (g *Gateway) LibFacets(o searchlib.FacetOpts) ([]searchlib.Facet, error) {
	if g.lib == nil {
		return nil, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().Facets(o)
}

// LibShape 返回库的客观形状指标。
func (g *Gateway) LibShape() (searchlib.Shape, error) {
	if g.lib == nil {
		return searchlib.Shape{}, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().Shape()
}

// IndexStats 返回 bleve 倒排索引统计。
func (g *Gateway) IndexStats() (uint64, []string, int64, error) {
	if g.lib == nil {
		return 0, nil, 0, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().IndexStats()
}

// IndexDict 返回指定字段的分词词典。
func (g *Gateway) IndexDict(field string) ([]string, error) {
	if g.lib == nil {
		return nil, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().IndexDict(field)
}

// IndexDoc 返回指定 ID 的文档在 bleve 里的字段内容。
func (g *Gateway) IndexDoc(id string) (map[string]interface{}, error) {
	if g.lib == nil {
		return nil, fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().IndexDoc(id)
}

// RebuildIndex 全量重建 bleve 倒排索引。
// LibJournalMode 查询搜索库 SQLite journal 模式（wal|delete|memory|off）。
func (g *Gateway) LibJournalMode() (string, error) {
	if g.lib == nil {
		return "", fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().JournalMode(), nil
}

// SetLibJournalMode 切换搜索库 SQLite journal 模式（wal|delete|memory|off）。
func (g *Gateway) SetLibJournalMode(mode string) (string, error) {
	if g.lib == nil {
		return "", fmt.Errorf("searchlib not enabled")
	}
	return g.lib.Store().SetJournalMode(mode)
}
