// Package local 实现本地搜索库供应商：基于 SQLite FTS5 倒排索引，
// 检索历史搜索沉淀的结果。作为跟 bing/duckduckgo 平级的独立供应商，
// 模型/前端可显式调用，不走网络，不做冷却。
package local

import (
	"fmt"

	"mysearch/internal/memory"
	"mysearch/internal/search"
)

type Provider struct {
	store *memory.Store
}

func New(store *memory.Store) *Provider {
	return &Provider{store: store}
}

func (p *Provider) ID() string    { return "local" }
func (p *Provider) Label() string { return "本地搜索库" }
func (p *Provider) NoAuth() bool  { return true }

func (p *Provider) Search(query string, max int, ctx search.Ctx) (search.Outcome, error) {
	if p.store == nil {
		return search.Outcome{}, fmt.Errorf("local: store not initialized")
	}
	hits := p.store.SearchFTS(query, max)
	if len(hits) == 0 {
		return search.Outcome{}, fmt.Errorf("local: no results")
	}
	results := []search.Result{}
	for _, h := range hits {
		out, _, _ := p.store.ByID(h.ID)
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
