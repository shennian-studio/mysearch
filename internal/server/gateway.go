// Package server 实现搜索网关 HTTP 端点 + 选路 + 记忆中间层。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"mysearch/internal/config"
	"mysearch/internal/memory"
	"mysearch/internal/monitor"
	"mysearch/internal/provider"
	"mysearch/internal/score"
	"mysearch/internal/search"
	"mysearch/internal/searchlib"
)

// Gateway 搜索网关
type Gateway struct {
	cfg         *config.Config
	store       *memory.Store
	lib         *searchlib.LibService
	monitor     *monitor.Monitor
	mu          sync.Mutex
	health      map[string]*healthEntry
	nextIndex   int
	nextIndexMu sync.Mutex
	lastGood    string // sticky 策略：记住上次成功的源，优先从该源开始
}

type healthEntry struct {
	CooldownUntil time.Time
	Fails         int   // 连续失败次数（决定冷却放大）
	Success       int64 // 累计成功
	Failure       int64 // 累计失败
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

func NewGateway(cfg *config.Config, store *memory.Store, mon *monitor.Monitor, lib *searchlib.LibService) *Gateway {
	return &Gateway{
		cfg: cfg, store: store, monitor: mon, lib: lib,
		health: map[string]*healthEntry{},
	}
}

// Search 核心搜索：
//  1) 自建搜索库作为第一层缓存（fresh=true 时跳过），命中直接返回；
//  2) 外网源串行轮询（round-robin / sticky），第一个非空结果返回；
//  3) 外网结果按 CacheFill 策略沉淀进搜索库，搜索库自己查询的结果绝不入库（无自循环）。
func (g *Gateway) Search(query string, tmpl string, max int, fresh bool) (search.Outcome, error) {
	ctx := context.Background()
	if max <= 0 {
		max = g.cfg.Memory.MaxResults
	}

	templates := g.selectTemplates(tmpl)
	if len(templates) == 0 {
		return search.Outcome{}, fmt.Errorf("no enabled provider")
	}

	// 搜索库是第一层缓存（fresh=true 时跳过，直接打外网）：命中就返回，避免重复付出外部请求
	if !fresh && g.lib != nil {
		items, err := g.lib.Search(query, max)
		if err == nil && len(items) > 0 {
			results := make([]search.Result, 0, len(items))
			for _, it := range items {
				results = append(results, it.ToResult(0))
			}
			return search.Outcome{
				Results:    results,
				Provider:   "searchlib",
				FromLib:    true,
				Confidence: 100,
			}, nil
		}
	}

	// 外网源串行轮询（round-robin / sticky）
	allTemplates := make([]string, 0, len(templates))
	allTemplates = append(allTemplates, templates...)

	// 选路：round-robin = 每次从 nextIndex 开始轮转；sticky = 记住上次成功的源，优先从它开始
	g.nextIndexMu.Lock()
	var startIdx int
	if g.cfg.Strategy == "sticky" && g.lastGood != "" {
		startIdx = 0
		for i, name := range allTemplates {
			if name == g.lastGood {
				startIdx = i
				break
			}
		}
	} else {
		startIdx = g.nextIndex % len(allTemplates)
		g.nextIndex++
	}
	g.nextIndexMu.Unlock()

	ordered := make([]string, 0, len(allTemplates))
	for i := 0; i < len(allTemplates); i++ {
		ordered = append(ordered, allTemplates[(startIdx+i)%len(allTemplates)])
	}

	// 串行搜索每个源，第一个有结果的就返回
	for _, name := range ordered {
		out, err := g.searchTemplate(ctx, name, query, max, nil)
		if err != nil {
			continue
		}
		if len(out.Results) == 0 {
			continue
		}

		// 外网搜过的都入库到 memory 层
		if g.store != nil {
			key := memory.SemanticKey(query, map[string]string{"t": tmpl})
			understanding, _ := json.Marshal(out)
			raw, _ := json.Marshal(out.Raw)
			conf := score.Rate(out)
			_ = g.store.Save(key, query, out.Provider, string(understanding), string(raw), conf)
		}
		// 沉淀到自建搜索库（外网源结果），可在设置页关闭
		if g.lib != nil && g.cfg.CacheFill {
			_, _ = g.lib.ImportOutcome(out, out.Provider)
		}

		// sticky 策略：记住最后成功的源
		g.nextIndexMu.Lock()
		g.lastGood = name
		g.nextIndexMu.Unlock()

		out.Confidence = score.Rate(out)
		return out, nil
	}

	return search.Outcome{}, fmt.Errorf("no enabled provider returned results")
}

// mergeOutcomes 把多个源的 Outcome 合并：去重（content_hash / URL），跨源排序。
func mergeOutcomes(outcomes []search.Outcome, max int) search.Outcome {
	seen := make(map[string]bool)
	merged := []search.Result{}

	// 收集所有结果
	for _, out := range outcomes {
		for _, r := range out.Results {
			key := r.URL
			if key == "" {
				key = r.Title
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			merged = append(merged, r)
		}
	}

	// 跨源排序：score DESC, position ASC
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Score != merged[j].Score {
			return merged[i].Score > merged[j].Score
		}
		return merged[i].Position < merged[j].Position
	})

	if len(merged) > max {
		merged = merged[:max]
	}

	// 重新编号位置
	for i := range merged {
		merged[i].Position = i + 1
	}

	// 取第一个非空的 provider 作为标识
	provider := "merged"
	for _, out := range outcomes {
		if out.Provider != "" && out.Provider != "searchlib" {
			provider = out.Provider
			break
		}
	}

	return search.Outcome{
		Results:   merged,
		Provider:  provider,
		FromLib:   false,
		Confidence: score.Rate(search.Outcome{Results: merged}),
	}
}

func (g *Gateway) selectTemplates(tmpl string) []string {
	if tmpl != "" {
		if t := g.cfg.Template(tmpl); t != nil && t.Enabled {
			return []string{tmpl}
		}
	}
	out := []string{}
	for name, t := range g.cfg.Templates {
		if t.Enabled {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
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

	// 本地搜索库：直接查 FTS5，不走网络，不做冷却/健康分
	if tpl.Type == "local" {
		return g.searchLocal(query, max)
	}

	p, err := provider.Build(tpl, inst)
	if err != nil {
		return search.Outcome{}, err
	}
	proxy, noProxy, ipFamily := g.cfg.EgressOf(inst)
	timeoutMs := 20000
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
		Ctx: ctx, Egress: search.Egress{Proxy: proxy, NoProxy: noProxy, IPFamily: ipFamily},
		APIKey: inst.APIKey, Extra: sctxExtra, TimeoutMs: timeoutMs,
	}
	out, err := p.Search(query, max, sctx)
	if err != nil {
		g.markFail(inst.ID, name)
		if g.monitor != nil {
			g.monitor.Record(502, name)
		}
		return search.Outcome{}, err
	}
	g.markOk(inst.ID)
	if g.monitor != nil {
		g.monitor.Record(200, name)
	}
	if len(out.Results) == 0 {
		return search.Outcome{}, fmt.Errorf("%s: empty results", name)
	}
	return out, nil
}

// searchLocal 查询本地搜索库（FTS5 倒排），返回历史搜索结果。
func (g *Gateway) searchLocal(query string, max int) (search.Outcome, error) {
	if g.store == nil {
		return search.Outcome{}, fmt.Errorf("local: memory store not enabled")
	}
	hits := g.store.SearchFTS(query, max)
	if len(hits) == 0 {
		return search.Outcome{}, fmt.Errorf("local: no results")
	}
	results := []search.Result{}
	for _, h := range hits {
		out, _, _ := g.store.ByID(h.ID)
		if out == nil {
			continue
		}
		for _, r := range out.Results {
			results = append(results, r)
		}
		if len(results) >= max {
			break
		}
	}
	if len(results) == 0 {
		return search.Outcome{}, fmt.Errorf("local: no results")
	}
	if len(results) > max {
		results = results[:max]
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
		// 全在冷却 → 兜底选冷却最早结束的那个，避免完全不可用
		var soonest time.Time
		for _, i := range insts {
			h := g.health[i.ID]
			if h == nil {
				return i
			}
			if soonest.IsZero() || h.CooldownUntil.Before(soonest) {
				soonest, best = h.CooldownUntil, i
			}
		}
	}
	if best == nil && len(insts) > 0 {
		best = insts[0]
	}
	return best
}

// markFail 失败：累计失败 + 按该供应商专属冷却时长隔离（次数越多冷却越久）
func (g *Gateway) markFail(id, template string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.health[id]
	if h == nil {
		h = &healthEntry{}
		g.health[id] = h
	}
	h.Fails++
	h.Failure++
	base := g.cfg.CooldownMs
	if tpl := g.cfg.Template(template); tpl != nil && tpl.CooldownMs > 0 {
		base = tpl.CooldownMs
	}
	if base <= 0 {
		base = 30000
	}
	h.CooldownUntil = time.Now().Add(time.Duration(base*(1+h.Fails)) * time.Millisecond)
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

// MemoryCount 记忆条数
func (g *Gateway) MemoryCount() (int64, error) {
	if g.store == nil {
		return 0, nil
	}
	return g.store.Stats()
}

// KnowledgeSearch 只查本地知识库（倒排检索 + 取回完整结果）
func (g *Gateway) KnowledgeSearch(query string) (map[string]any, error) {
	if g.store == nil {
		return map[string]any{"results": []any{}, "note": "memory store not enabled"}, nil
	}
	hits := g.store.SearchFTS(query, 20)
	results := []map[string]any{}
	for _, h := range hits {
		out, _, _ := g.store.ByID(h.ID)
		if out == nil {
			continue
		}
		results = append(results, map[string]any{
			"id": h.ID, "confidence": h.Confidence, "hit_count": h.HitCount,
			"results": out.Results, "provider": out.Provider,
		})
	}
	count, _ := g.store.Stats()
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
			"cooldown_left_ms": max64(0, e.CooldownUntil.Sub(time.Now()).Milliseconds()),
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
	if g.store == nil {
		return 0, fmt.Errorf("store not enabled")
	}
	n := 0
	for _, it := range items {
		if strings.TrimSpace(it.Query) == "" || len(it.Results) == 0 {
			continue
		}
		key := memory.SemanticKey(it.Query, map[string]string{"t": it.Provider})
		understanding, _ := json.Marshal(search.Outcome{Results: it.Results, Provider: it.Provider})
		raw, _ := json.Marshal(it.Raw)
		conf := it.Confidence
		if conf <= 0 {
			conf = 60
		}
		if err := g.store.Save(key, it.Query, it.Provider, string(understanding), string(raw), conf); err != nil {
			continue
		}
		n++
	}
	return n, nil
}
