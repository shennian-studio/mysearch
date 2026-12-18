package server

// searchTemplate 空结果 + 重试补测。

import (
	"context"
	"errors"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/search"
)

func TestSearchTemplateEmptyResults(t *testing.T) {
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return &fakeProvider{results: nil}, nil
	}
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			"t1": {Name: "t1", Type: "duckduckgo", Label: "t1", Enabled: true, Kind: "scrape"},
		},
		Instances: []*config.Instance{
			{ID: "t1-1", Template: "t1", Name: "t1-1", Enabled: true, ProxyPool: "empty_test"},
		},
		Search: config.SearchConfig{ProviderTimeoutMs: 5000},
	}
	g := NewGateway(cfg, nil, nil)
	if _, err := g.searchTemplate(context.Background(), "t1", "go", 5, nil); err == nil {
		t.Error("空结果应报错")
	}
}

func TestSearchTemplateRetry(t *testing.T) {
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	var calls int
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return &fakeProvider{
			searchFn: func(q string, max int, ctx search.Ctx) (search.Outcome, error) {
				calls++
				if calls == 1 {
					return search.Outcome{}, errors.New("boom")
				}
				return search.Outcome{Results: []search.Result{{Title: "x", URL: "https://x.com/"}}}, nil
			},
		}, nil
	}
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			"t1": {Name: "t1", Type: "duckduckgo", Label: "t1", Enabled: true, Kind: "scrape"},
		},
		Instances: []*config.Instance{
			{ID: "t1-1", Template: "t1", Name: "t1-1", Enabled: true, ProxyPool: "retry_test"},
		},
		Search: config.SearchConfig{ProviderTimeoutMs: 5000, RetryCount: 1, RetrySleepMs: 0},
	}
	g := NewGateway(cfg, nil, nil)
	out, err := g.searchTemplate(context.Background(), "t1", "go", 5, nil)
	if err != nil || len(out.Results) == 0 {
		t.Fatalf("重试应成功: %v", err)
	}
	if calls != 2 {
		t.Errorf("应调 2 次, got %d", calls)
	}
}
