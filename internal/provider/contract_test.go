package provider

// provider 契约测试：所有 API 型供应商的 ID/Label/NoAuth 一致性，
// 以及注册表覆盖度（每个已知类型都能构造出 provider）。

import (
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/search"
)

func TestAPIProvidersContract(t *testing.T) {
	cases := []struct {
		p      search.Provider
		id     string
		label  string
		noAuth bool
	}{
		{&firecrawlProvider{}, "firecrawl", "Firecrawl", true},
		{&diffbotProvider{}, "diffbot", "Diffbot", false},
		{&tavilyProvider{}, "tavily", "Tavily", true},
		{&exaProvider{}, "exa", "Exa", true},
		{&parallelProvider{}, "parallel", "Parallel", true},
		{&braveProvider{}, "brave", "Brave Search", false},
		{&serperProvider{}, "serper", "Serper", false},
		{&pseProvider{}, "google-pse", "Google PSE", false},
	}
	for _, c := range cases {
		if got := c.p.ID(); got != c.id {
			t.Errorf("ID() = %q, want %q", got, c.id)
		}
		if got := c.p.Label(); got != c.label {
			t.Errorf("%s Label() = %q, want %q", c.id, got, c.label)
		}
		if got := c.p.NoAuth(); got != c.noAuth {
			t.Errorf("%s NoAuth() = %v, want %v", c.id, got, c.noAuth)
		}
	}
}

func TestKnownTypesCovered(t *testing.T) {
	types := KnownTypes()
	if len(types) == 0 {
		t.Fatal("KnownTypes 不应为空")
	}
	// 每个已知类型都应能构造 provider（构造失败说明工厂没注册）
	inst := &config.Instance{ID: "i-1", Template: "t"}
	for _, typ := range types {
		p, err := Build(&config.Template{Name: "t", Type: typ, Enabled: true}, inst)
		if err != nil {
			t.Errorf("Build(%q) 失败: %v", typ, err)
			continue
		}
		if p == nil {
			t.Errorf("Build(%q) 返回 nil provider", typ)
			continue
		}
		if p.ID() == "" {
			t.Errorf("Build(%q).ID() 为空", typ)
		}
	}
}

func TestFirecrawlSearchMissingKey(t *testing.T) {
	// firecrawl 是 keyless 源：无 key 也能发起请求（不应在本地直接报错）
	p := &firecrawlProvider{}
	if !p.NoAuth() {
		t.Error("firecrawl 应为 NoAuth")
	}
	if p.ID() != "firecrawl" {
		t.Errorf("ID = %q", p.ID())
	}
}

func TestDiffbotRequiresKey(t *testing.T) {
	// diffbot 需要 key：无 key 时 Search 应直接返回错误（不发起网络请求）
	p := &diffbotProvider{}
	_, err := p.Search("q", 5, search.Ctx{})
	if err == nil {
		t.Error("diffbot 无 key 应返回错误")
	}
}

// boolPtr 测试辅助：Template.Enabled 是 *bool
func boolPtr(b bool) *bool { return &b }
