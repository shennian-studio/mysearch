package server

// searchPoll / searchAggregate：注入 fake provider，覆盖网关搜索策略全逻辑。

import (
	"errors"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/monitor"
	"mysearch/internal/search"
)

// fakeProvider 返回固定结果的假 provider。
type fakeProvider struct {
	results  []search.Result
	err      error
	searchFn func(q string, max int, ctx search.Ctx) (search.Outcome, error)
}

func (f *fakeProvider) ID() string    { return "fake" }
func (f *fakeProvider) Label() string { return "Fake" }
func (f *fakeProvider) NoAuth() bool  { return true }
func (f *fakeProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	if f.searchFn != nil {
		return f.searchFn(q, max, ctx)
	}
	if f.err != nil {
		return search.Outcome{}, f.err
	}
	return search.Outcome{Results: f.results, Provider: "fake"}, nil
}

// newPollGateway 造一个有单模板/实例的网关，且 buildProviderFn 返回 fake。
func newPollGateway(t *testing.T, tmpl string, results []search.Result, err error, strategy string) *Gateway {
	t.Helper()
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return &fakeProvider{results: results, err: err}, nil
	}
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			tmpl: {Name: tmpl, Type: "duckduckgo", Label: tmpl, Enabled: true, Kind: "scrape"},
		},
		Instances: []*config.Instance{
			{ID: tmpl + "-1", Template: tmpl, Name: tmpl + "-1", Enabled: true},
		},
		Default:  tmpl,
		Strategy: strategy,
	}
	g := NewGateway(cfg, monitor.New("", 10, 20), nil)
	return g
}

func TestSearchPollSuccess(t *testing.T) {
	g := newPollGateway(t, "duckduckgo", []search.Result{
		{Title: "A", URL: "https://a.com/1"},
		{Title: "B", URL: "https://b.com/2"},
	}, nil, "round-robin")
	out, err := g.searchPoll("go", "", 5)
	if err != nil {
		t.Fatalf("searchPoll 失败: %v", err)
	}
	if len(out.Results) != 2 {
		t.Errorf("应 2 条, got %d", len(out.Results))
	}
	if out.Provider != "fake" {
		t.Errorf("Provider = %q", out.Provider)
	}
}

func TestSearchPollAllFail(t *testing.T) {
	g := newPollGateway(t, "duckduckgo", nil, errors.New("provider down"), "round-robin")
	if _, err := g.searchPoll("go", "", 5); err == nil {
		t.Error("全失败应返回错误")
	}
}

func TestSearchPollNoTemplates(t *testing.T) {
	g := NewGateway(&config.Config{Templates: map[string]*config.Template{}}, monitor.New("", 10, 20), nil)
	if _, err := g.searchPoll("go", "", 5); err == nil {
		t.Error("无模板应返回错误")
	}
}

func TestSearchPollEmptyError(t *testing.T) {
	g := newPollGateway(t, "duckduckgo", nil, nil, "round-robin") // 成功但空结果
	if _, err := g.searchPoll("go", "", 5); err == nil {
		t.Error("空结果应返回错误")
	}
}

func TestSearchPollSticky(t *testing.T) {
	g := newPollGateway(t, "duckduckgo", []search.Result{{Title: "A", URL: "https://a.com/1"}}, nil, "sticky")
	if _, err := g.searchPoll("go", "", 5); err != nil {
		t.Fatalf("searchPoll 失败: %v", err)
	}
	if g.lastGood != "duckduckgo" {
		t.Errorf("sticky 后 lastGood = %q", g.lastGood)
	}
}

// ---- searchAggregate ----

func newAggGateway(t *testing.T, templates map[string][]search.Result, strategy string) *Gateway {
	t.Helper()
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return &fakeProvider{results: templates[tpl.Name]}, nil
	}
	tmpls := map[string]*config.Template{}
	insts := []*config.Instance{}
	for name := range templates {
		tmpls[name] = &config.Template{Name: name, Type: "duckduckgo", Enabled: true, Kind: "scrape"}
		insts = append(insts, &config.Instance{ID: name + "-1", Template: name, Enabled: true})
	}
	cfg := &config.Config{
		Templates: tmpls,
		Instances: insts,
		Default:   "ddg",
		Strategy:  strategy,
	}
	return NewGateway(cfg, monitor.New("", 10, 20), nil)
}

func TestSearchAggregateSuccess(t *testing.T) {
	g := newAggGateway(t, map[string][]search.Result{
		"ddg": {
			{Title: "A", URL: "https://a.com/1"},
			{Title: "B", URL: "https://b.com/2"},
		},
		"bing": {
			{Title: "C", URL: "https://c.com/3"},
		},
	}, "round-robin")
	out, err := g.searchAggregate("go", "", 5)
	if err != nil {
		t.Fatalf("searchAggregate 失败: %v", err)
	}
	if len(out.Results) != 3 {
		t.Errorf("聚合应 3 条, got %d", len(out.Results))
	}
}

func TestSearchAggregateMaxCap(t *testing.T) {
	g := newAggGateway(t, map[string][]search.Result{
		"ddg": {
			{Title: "A", URL: "https://a.com/1"},
			{Title: "B", URL: "https://b.com/2"},
			{Title: "C", URL: "https://c.com/3"},
		},
	}, "round-robin")
	out, err := g.searchAggregate("go", "", 2)
	if err != nil {
		t.Fatalf("searchAggregate 失败: %v", err)
	}
	if len(out.Results) > 2 {
		t.Errorf("max=2 应 ≤2 条, got %d", len(out.Results))
	}
}

func TestSearchAggregateAllFail(t *testing.T) {
	g := newAggGateway(t, map[string][]search.Result{}, "round-robin")
	// 所有 provider 失败（空 results，返回成功空 Outcome → 空结果 → 错误）
	if _, err := g.searchAggregate("go", "", 5); err == nil {
		t.Error("无任何结果应返回错误")
	}
}

func TestSearchPollRetriesUseFakeProvider(t *testing.T) {
	// 验证 searchTemplate 的重试路径：第一次失败、第二次成功
	calls := 0
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		return &flakyProvider{calls: &calls}, nil
	}
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			"ddg": {Name: "ddg", Type: "duckduckgo", Enabled: true, Kind: "scrape"},
		},
		Instances: []*config.Instance{
			{ID: "ddg-1", Template: "ddg", Enabled: true},
		},
		Default:  "ddg",
		Strategy: "round-robin",
	}
	cfg.Search.RetryCount = 1
	cfg.Search.RetrySleepMs = 0
	g := NewGateway(cfg, monitor.New("", 10, 20), nil)
	out, err := g.searchPoll("go", "", 5)
	if err != nil {
		t.Fatalf("重试应成功: %v", err)
	}
	if len(out.Results) != 1 || out.Results[0].URL != "https://a.com/1" {
		t.Errorf("重试结果异常: %+v", out.Results)
	}
	if calls != 2 {
		t.Errorf("应重试 1 次, calls = %d", calls)
	}
}

// flakyProvider 第一次失败、第二次成功。
type flakyProvider struct{ calls *int }

func (f *flakyProvider) ID() string    { return "flaky" }
func (f *flakyProvider) Label() string { return "Flaky" }
func (f *flakyProvider) NoAuth() bool  { return true }
func (f *flakyProvider) Search(q string, max int, ctx search.Ctx) (search.Outcome, error) {
	*f.calls++
	if *f.calls == 1 {
		return search.Outcome{}, errors.New("first fail")
	}
	return search.Outcome{Results: []search.Result{{Title: "A", URL: "https://a.com/1"}}, Provider: "flaky"}, nil
}
