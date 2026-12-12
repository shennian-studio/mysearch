package provider

import (
	"testing"

	"mysearch/internal/config"
)

func TestKnownTypesIncludesCore(t *testing.T) {
	types := KnownTypes()
	// 注意：local 类型不走 provider（gateway 里特殊处理），故不在此列表
	want := []string{"bing", "duckduckgo", "searxng", "baidu-moli", "bing-moli", "searxng-moli", "so360-moli", "quark-moli", "marginalia-moli"}
	for _, w := range want {
		found := false
		for _, got := range types {
			if got == w {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("type %q missing from registry", w)
		}
	}
}

func TestBuildKnownType(t *testing.T) {
	cases := []string{"bing", "duckduckgo", "baidu-moli", "bing-moli", "searxng-moli", "so360-moli", "marginalia-moli"}
	for _, typ := range cases {
		tpl := &config.Template{Name: "t", Type: typ, Enabled: true}
		p, err := Build(tpl, &config.Instance{ID: "i-1", Template: "t"})
		if err != nil {
			t.Errorf("Build(%s): %v", typ, err)
			continue
		}
		if p == nil {
			t.Errorf("Build(%s) returned nil provider", typ)
			continue
		}
		if p.ID() == "" {
			t.Errorf("Build(%s) provider has empty ID", typ)
		}
	}
}

func TestBuildUnknownType(t *testing.T) {
	tpl := &config.Template{Name: "t", Type: "no-such-type", Enabled: true}
	if _, err := Build(tpl, &config.Instance{ID: "i-1"}); err == nil {
		t.Error("unknown type should return error")
	}
}

func TestBuildSearxngPassesExtra(t *testing.T) {
	tpl := &config.Template{Name: "t", Type: "searxng", Enabled: true}
	inst := &config.Instance{
		ID: "i-1", Template: "t",
		Extra: map[string]string{"instances": "https://a.example", "egress": `{"mihomo":"http://m:1"}`},
	}
	p, err := Build(tpl, inst)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if p.ID() != "searxng" {
		t.Errorf("provider id = %q", p.ID())
	}
}
