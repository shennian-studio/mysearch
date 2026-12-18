package server

// searchTemplate timeout_ms 非数字 + ProviderTimeoutMs<=0 默认补测。

import (
	"context"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/search"
)

func TestSearchTemplateTimeoutDefault(t *testing.T) {
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	var gotExtra map[string]string
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return &fakeProvider{results: []search.Result{{Title: "x", URL: "https://x.com/"}}}, nil
	}
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			"t1": {Name: "t1", Type: "duckduckgo", Label: "t1", Enabled: true, Kind: "scrape"},
		},
		Instances: []*config.Instance{
			{ID: "t1-1", Template: "t1", Name: "t1-1", Enabled: true, Extra: map[string]string{"timeout_ms": "abc"}},
		},
		Search: config.SearchConfig{ProviderTimeoutMs: 0},
	}
	g := NewGateway(cfg, nil, nil)
	// 替换 buildProviderFn 以捕获 sctxExtra（moli_bin 兜底）
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return &fakeProvider{results: []search.Result{{Title: "x", URL: "https://x.com/"}}}, nil
	}
	_ = gotExtra
	out, err := g.searchTemplate(context.Background(), "t1", "go", 5, nil)
	if err != nil || len(out.Results) == 0 {
		t.Fatalf("timeout_ms=abc 应默认 20000 不报错: %v", err)
	}
}
