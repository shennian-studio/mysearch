package server

// searchPoll 的够数阈值/源数上限（minResults/maxProviders）：
// 默认必须等价于旧行为（只问一个源），配高时才继续问并合并去重，且受硬上限约束。

import (
	"errors"
	"sync/atomic"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/monitor"
	"mysearch/internal/search"
)

// newMultiPollGateway 造 n 个模板的网关，第 i 个源返回 urls[i]，并返回被调用计数器。
func newMultiPollGateway(t *testing.T, urls [][]string, mc, mp int) (*Gateway, *int32) {
	t.Helper()
	var calls int32
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })

	templates := map[string]*config.Template{}
	instances := []*config.Instance{}
	byTmpl := map[string][]string{}
	for i, us := range urls {
		name := "src" + string(rune('a'+i))
		templates[name] = &config.Template{Name: name, Type: "duckduckgo", Label: name, Enabled: true, Kind: "scrape"}
		instances = append(instances, &config.Instance{ID: name + "-1", Template: name, Name: name + "-1", Enabled: true})
		byTmpl[name] = us
	}
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		atomic.AddInt32(&calls, 1)
		var res []search.Result
		for _, u := range byTmpl[tpl.Name] {
			res = append(res, search.Result{Title: "t", URL: u})
		}
		return &fakeProvider{results: res}, nil
	}
	cfg := &config.Config{
		Templates: templates,
		Instances: instances,
		Strategy:  "round-robin",
		Search:    config.SearchConfig{MinResults: mc, MaxProviders: mp},
	}
	g := NewGateway(cfg, monitor.New("", 10, 20), nil)
	return g, &calls
}

// 默认 1/1：只问一个源，行为与旧轮询完全一致。
func TestPollDefaultAsksOneProvider(t *testing.T) {
	g, calls := newMultiPollGateway(t, [][]string{
		{"https://a.com/1"},
		{"https://b.com/1"},
		{"https://c.com/1"},
	}, 1, 1)
	out, err := g.searchPoll("go", "", 5)
	if err != nil {
		t.Fatalf("searchPoll 失败: %v", err)
	}
	if len(out.Results) != 1 {
		t.Errorf("默认应只拿一个源的结果, got %d", len(out.Results))
	}
	if n := atomic.LoadInt32(calls); n != 1 {
		t.Errorf("默认应只问 1 个源, got %d", n)
	}
}

// minResults=2, maxProviders=2：第一个源给 1 条不够，继续问第二个并合并。
func TestPollTopUpToMinResults(t *testing.T) {
	g, calls := newMultiPollGateway(t, [][]string{
		{"https://a.com/1"},
		{"https://b.com/1", "https://b.com/2"},
		{"https://c.com/1"},
	}, 2, 2)
	out, err := g.searchPoll("go", "", 5)
	if err != nil {
		t.Fatalf("searchPoll 失败: %v", err)
	}
	if len(out.Results) != 3 {
		t.Errorf("应合并 1+2=3 条, got %d", len(out.Results))
	}
	if n := atomic.LoadInt32(calls); n != 2 {
		t.Errorf("应问 2 个源, got %d", n)
	}
}

// 合并必须按 URL 去重。
func TestPollMergeDedup(t *testing.T) {
	g, _ := newMultiPollGateway(t, [][]string{
		{"https://same.com/x"},
		{"https://same.com/x", "https://new.com/y"},
	}, 3, 2)
	out, err := g.searchPoll("go", "", 5)
	if err != nil {
		t.Fatalf("searchPoll 失败: %v", err)
	}
	if len(out.Results) != 2 {
		t.Errorf("去重后应 2 条, got %d: %+v", len(out.Results), out.Results)
	}
}

// maxProviders 是硬上限：即使还没够数也不能继续问。
func TestPollMaxProvidersCap(t *testing.T) {
	g, calls := newMultiPollGateway(t, [][]string{
		{"https://a.com/1"},
		{"https://b.com/1"},
		{"https://c.com/1"},
	}, 5, 2)
	out, err := g.searchPoll("go", "", 5)
	if err != nil {
		t.Fatalf("searchPoll 失败: %v", err)
	}
	if n := atomic.LoadInt32(calls); n != 2 {
		t.Errorf("maxProviders=2 时最多问 2 个源, got %d", n)
	}
	if len(out.Results) != 2 {
		t.Errorf("应拿 2 条, got %d", len(out.Results))
	}
}

// 失败的源也算消耗额度（额度已花出去），不能无限重试别的源。
func TestPollFailedProviderCountsAgainstBudget(t *testing.T) {
	var calls int32
	old := buildProviderFn
	t.Cleanup(func() { buildProviderFn = old })
	buildProviderFn = func(tpl *config.Template, inst *config.Instance) (search.Provider, error) {
		atomic.AddInt32(&calls, 1)
		return &fakeProvider{err: errors.New("down")}, nil
	}
	cfg := &config.Config{
		Templates: map[string]*config.Template{
			"a": {Name: "a", Type: "duckduckgo", Enabled: true},
			"b": {Name: "b", Type: "duckduckgo", Enabled: true},
			"c": {Name: "c", Type: "duckduckgo", Enabled: true},
		},
		Instances: []*config.Instance{
			{ID: "a-1", Template: "a", Name: "a-1", Enabled: true},
			{ID: "b-1", Template: "b", Name: "b-1", Enabled: true},
			{ID: "c-1", Template: "c", Name: "c-1", Enabled: true},
		},
		Strategy: "round-robin",
		Search:   config.SearchConfig{MinResults: 3, MaxProviders: 2},
	}
	g := NewGateway(cfg, monitor.New("", 10, 20), nil)
	if _, err := g.searchPoll("go", "", 5); err == nil {
		t.Fatal("全失败应返回错误")
	}
	if n := atomic.LoadInt32(&calls); n != 2 {
		t.Errorf("失败源也应计入额度上限 2, got %d", n)
	}
}

// 配置校验：minResults > maxProviders 不可能满足，应直接拒绝。
func TestValidateMinResultsLeMaxProviders(t *testing.T) {
	c := config.DefaultConfig()
	c.Default = "" // 默认模板名在空 Templates 里不存在，与本测试无关
	c.Search.MinResults = 5
	c.Search.MaxProviders = 2
	if v := c.Validate(); v.OK() {
		t.Error("minResults(5) > maxProviders(2) 应校验失败")
	}
	c.Search.MaxProviders = 5
	if v := c.Validate(); !v.OK() {
		t.Errorf("minResults=5,maxProviders=5 应通过: %v", v.Errors)
	}
}

// provider="a,b" 只问点名的两个源，不碰其他源的额度。
func TestSelectTemplatesCommaList(t *testing.T) {
	g, calls := newMultiPollGateway(t, [][]string{
		{"https://a.com/1"},
		{"https://b.com/1"},
		{"https://c.com/1"},
	}, 5, 5)
	out, err := g.searchPoll("go", "srca,srcb", 5)
	if err != nil {
		t.Fatalf("searchPoll 失败: %v", err)
	}
	if n := atomic.LoadInt32(calls); n != 2 {
		t.Errorf("只应问点名的 2 个源, got %d", n)
	}
	if len(out.Results) != 2 {
		t.Errorf("应合并 2 条, got %d", len(out.Results))
	}
}

// 逗号列表里有一个不存在的源 → 明确报错，不静默只搜另一个。
func TestSelectTemplatesCommaListUnknown(t *testing.T) {
	g, _ := newMultiPollGateway(t, [][]string{{"https://a.com/1"}}, 1, 1)
	if _, err := g.searchPoll("go", "srca,ghost", 5); err == nil {
		t.Fatal("点名了不存在的源应报错")
	}
}

// 重复点名同一个源只算一次。
func TestSelectTemplatesCommaDedup(t *testing.T) {
	g, calls := newMultiPollGateway(t, [][]string{
		{"https://a.com/1"},
		{"https://b.com/1"},
	}, 5, 5)
	if _, err := g.searchPoll("go", "srca,srca", 5); err != nil {
		t.Fatalf("searchPoll 失败: %v", err)
	}
	if n := atomic.LoadInt32(calls); n != 1 {
		t.Errorf("重复源应只问一次, got %d", n)
	}
}
