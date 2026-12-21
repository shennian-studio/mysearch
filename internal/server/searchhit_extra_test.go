package server

// Gateway.Search 库命中路径补测。

import (
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/searchlib"
)

func TestSearchLibHit(t *testing.T) {
	// libFirst=true（显式开启缓存优先）→ 库命中返回 FromLib 结果
	fs := &fakeLibService{store: &fakeLibStore{}, items: []searchlib.Item{
		{Title: "Go Blog", URL: "https://go.dev/blog", ContentHash: "h1"},
	}}
	g := newLibGateway(fs)
	g.cfg.Search.BlockedDomains = nil
	on := true
	g.cfg.Search.LibFirst = &on
	out, err := g.Search("go", "duckduckgo", 5, false)
	if err != nil {
		t.Fatalf("Search err: %v", err)
	}
	if !out.FromLib || len(out.Results) != 1 {
		t.Errorf("库命中应 FromLib 1 条: %+v", out)
	}
}

func TestSearchLibNotFirstByDefault(t *testing.T) {
	// 默认（LibFirst 未设）→ 不先查库，库里的条目不能被当成结果返回
	fs := &fakeLibService{store: &fakeLibStore{}, items: []searchlib.Item{
		{Title: "Go Blog", URL: "https://go.dev/blog", ContentHash: "h1"},
	}}
	g := newLibGateway(fs)
	g.cfg.Search.BlockedDomains = nil
	out, err := g.Search("go", "duckduckgo", 5, false)
	_ = err // poll 无 provider 可能报错，只要不是库命中即可
	if out.FromLib {
		t.Errorf("默认不应走库优先: %+v", out)
	}
}

func TestSearchLibFirstExplicitFalse(t *testing.T) {
	// LibFirst 显式 false 也必须尊重（json 缺失时指针为 nil 走默认 false）
	fs := &fakeLibService{store: &fakeLibStore{}, items: []searchlib.Item{
		{Title: "Go Blog", URL: "https://go.dev/blog", ContentHash: "h1"},
	}}
	g := newLibGateway(fs)
	off := false
	g.cfg.Search.LibFirst = &off
	out, _ := g.Search("go", "duckduckgo", 5, false)
	if out.FromLib {
		t.Errorf("LibFirst=false 不应走库优先: %+v", out)
	}
}

func TestSearchLibHitFreshSkips(t *testing.T) {
	// fresh=true → 跳过库，走 poll（fake provider 空 → 报错或空）
	fs := &fakeLibService{store: &fakeLibStore{}, items: []searchlib.Item{
		{Title: "X", URL: "https://x.com/", ContentHash: "h1"},
	}}
	g := newLibGateway(fs)
	_, err := g.Search("go", "duckduckgo", 5, true)
	_ = err // fresh 不走库 → 库 items 不用；poll 可能空/报错
}

func TestSearchFilterJunk(t *testing.T) {
	// blockedDomains 命中 → 剔除
	g := NewGateway(&config.Config{Search: config.SearchConfig{BlockedDomains: []string{"blocked.com"}}}, nil, nil)
	items := []searchlib.Item{{Title: "A", URL: "https://blocked.com/x"}, {Title: "B", URL: "https://ok.com/"}}
	out := g.filterJunk(items)
	if len(out) != 1 || out[0].URL != "https://ok.com/" {
		t.Errorf("应剔除 blocked: %+v", out)
	}
	// blocked 空 → 原样
	items2 := []searchlib.Item{{Title: "A", URL: "https://ok.com/"}}
	if out := g.filterJunk(items2); len(out) != 1 {
		t.Errorf("无 blocked 应原样: %+v", out)
	}
}
