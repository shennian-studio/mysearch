// Package server 实现搜索网关 HTTP 端点 + 选路 + 记忆中间层。
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"mysearch/internal/config"
	"mysearch/internal/memory"
	"mysearch/internal/provider"
	"mysearch/internal/score"
	"mysearch/internal/search"
)

// Gateway 搜索网关
type Gateway struct {
	cfg     *config.Config
	store   *memory.Store
	mu      sync.Mutex
	health  map[string]*healthEntry
	rr      map[string]int
}

type healthEntry struct {
	CooldownUntil time.Time
	Fails         int
}

func NewGateway(cfg *config.Config, store *memory.Store) *Gateway {
	return &Gateway{
		cfg: cfg, store: store,
		health: map[string]*healthEntry{}, rr: map[string]int{},
	}
}

// Search 核心搜索：记忆层先行 → 未命中走 provider → 综合 → 沉淀
func (g *Gateway) Search(query string, tmpl string, max int, fresh bool) (search.Outcome, error) {
	ctx := context.Background()
	if max <= 0 {
		max = g.cfg.Memory.MaxResults
	}
	key := memory.SemanticKey(query, map[string]string{"t": tmpl})
	extra := map[string]string{}
	if tmpl != "" {
		extra["template"] = tmpl
	}

	// 记忆层先行（fresh=true 绕过）
	if !fresh {
		decision := score.Evaluate(g.store, key, query, g.cfg.Memory.ConfidenceMin, g.cfg.Memory.ScoreThreshold)
		if decision.UseCache && decision.Outcome != nil {
			return *decision.Outcome, nil
		}
	}

	// 选模板：指定 > 默认；找不到则遍历所有启用模板
	templates := g.selectTemplates(tmpl)
	if len(templates) == 0 {
		return search.Outcome{}, fmt.Errorf("no enabled provider")
	}

	var lastErr error
	for _, name := range templates {
		out, err := g.searchTemplate(ctx, name, query, max, extra)
		if err != nil {
			lastErr = err
			continue
		}
		// 沉淀记忆（只增不减）
		if g.store != nil {
			understanding, _ := json.Marshal(out)
			raw, _ := json.Marshal(out.Raw)
			conf := score.Rate(out)
			_ = g.store.Save(key, query, out.Provider, string(understanding), string(raw), conf)
		}
		out.Confidence = score.Rate(out)
		return out, nil
	}
	return search.Outcome{}, lastErr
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
	// 选一个健康实例（round-robin + 冷却过滤）
	var inst *config.Instance
	now := time.Now()
	g.mu.Lock()
	for _, i := range insts {
		if h, ok := g.health[i.ID]; ok && h.CooldownUntil.After(now) {
			continue
		}
		idx := g.rr[name] % len(insts)
		inst = insts[idx]
		g.rr[name]++
		break
	}
	if inst == nil {
		inst = insts[0]
	}
	g.mu.Unlock()

	p, err := provider.Build(tpl, inst)
	if err != nil {
		return search.Outcome{}, err
	}
	proxy, noProxy, ipFamily := g.cfg.EgressOf(inst)
	timeoutMs := 20000
	sctx := search.Ctx{
		Ctx: ctx, Egress: search.Egress{Proxy: proxy, NoProxy: noProxy, IPFamily: ipFamily},
		APIKey: inst.APIKey, Extra: inst.Extra, TimeoutMs: timeoutMs,
	}
	out, err := p.Search(query, max, sctx)
	if err != nil {
		g.markFail(inst.ID)
		return search.Outcome{}, err
	}
	g.markOk(inst.ID)
	if len(out.Results) == 0 {
		return search.Outcome{}, fmt.Errorf("%s: empty results", name)
	}
	return out, nil
}

func (g *Gateway) markFail(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.health[id]
	if h == nil {
		h = &healthEntry{}
		g.health[id] = h
	}
	h.Fails++
	h.CooldownUntil = time.Now().Add(time.Duration(g.cfg.CooldownMs*(1+h.Fails)) * time.Millisecond)
}

func (g *Gateway) markOk(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if h := g.health[id]; h != nil {
		h.Fails = 0
		h.CooldownUntil = time.Time{}
	}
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
		h[id] = map[string]any{"fails": e.Fails, "cooldown": e.CooldownUntil.After(time.Now())}
	}
	return map[string]any{"health": h, "templates": len(g.cfg.Templates), "instances": len(g.cfg.Instances)}
}
