package server

// searchTemplate buildProviderFn err / 冷却 / unknown 分支补测。

import (
	"context"
	"errors"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/search"
)

func TestSearchTemplateBuildErr(t *testing.T) {
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return nil, errors.New("build fail")
	}
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			"t1": {Name: "t1", Type: "duckduckgo", Label: "t1", Enabled: true, Kind: "scrape"},
		},
		Instances: []*config.Instance{
			{ID: "t1-1", Template: "t1", Name: "t1-1", Enabled: true},
		},
	}
	g := NewGateway(cfg, nil, nil)
	_, err := g.searchTemplate(context.Background(), "t1", "go", 5, nil)
	if err == nil {
		t.Error("buildProviderFn err 应传递")
	}
}

func TestSearchTemplateTimeoutMs(t *testing.T) {
	// 实例 extra timeout_ms 优先
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return &fakeProvider{results: []search.Result{{Title: "x", URL: "https://x.com/"}}}, nil
	}
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			"t1": {Name: "t1", Type: "duckduckgo", Label: "t1", Enabled: true, Kind: "scrape"},
		},
		Instances: []*config.Instance{
			{ID: "t1-1", Template: "t1", Name: "t1-1", Enabled: true, Extra: map[string]string{"timeout_ms": "5000"}},
		},
		Search: config.SearchConfig{ProviderTimeoutMs: 20000},
	}
	g := NewGateway(cfg, nil, nil)
	out, err := g.searchTemplate(context.Background(), "t1", "go", 5, nil)
	if err != nil || len(out.Results) == 0 {
		t.Fatalf("timeout_ms 搜索失败: %v", err)
	}
}
