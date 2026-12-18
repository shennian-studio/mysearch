package server

// server 纯函数测试：max64 / BuildRanker / confParams / filterJunk / pickStart。

import (
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/monitor"
	"mysearch/internal/searchlib"
)

func TestMax64(t *testing.T) {
	cases := []struct{ a, b, want int64 }{
		{1, 2, 2}, {2, 1, 2}, {0, 0, 0}, {-1, 5, 5},
	}
	for _, c := range cases {
		if got := max64(c.a, c.b); got != c.want {
			t.Errorf("max64(%d,%d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestBuildRankerDefault(t *testing.T) {
	r := BuildRanker(config.SearchConfig{Algorithm: "default"})
	if r == nil {
		t.Error("default 算法应返回 ranker")
	}
}

func TestBuildRankerLua(t *testing.T) {
	r := BuildRanker(config.SearchConfig{Algorithm: "lua", AlgorithmScript: "return 1"})
	if r == nil {
		t.Error("lua 算法应返回 ranker（脚本非法时回落）")
	}
}

func TestConfParams(t *testing.T) {
	gw := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	gw.cfg.Search.Confidence = config.ConfidenceConfig{Base: 1, Step8: 2, Step4: 3, Step2: 4, Step1: 5, Engine3: 6, Engine2: 7, Answer: 8, Max: 9}
	p := gw.confParams()
	if p.Base != 1 || p.Step8 != 2 || p.Step4 != 3 || p.Step2 != 4 || p.Step1 != 5 ||
		p.Engine3 != 6 || p.Engine2 != 7 || p.Answer != 8 || p.Max != 9 {
		t.Errorf("confParams 透传异常: %+v", p)
	}
}

func TestFilterJunk(t *testing.T) {
	gw := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	gw.cfg.Search.BlockedDomains = []string{"bad.com"}
	items := []searchlib.Item{
		{Title: "ok", URL: "https://good.com/a"},
		{Title: "bad", URL: "https://bad.com/x"},
		{Title: "sub", URL: "https://sub.bad.com/y"},
	}
	got := gw.filterJunk(items)
	if len(got) != 1 || got[0].URL != "https://good.com/a" {
		t.Errorf("filterJunk 应只剩 good, got %d 条", len(got))
	}
}

func TestFilterJunkNoBlocked(t *testing.T) {
	gw := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	items := []searchlib.Item{{Title: "a", URL: "https://x.com"}}
	if got := gw.filterJunk(items); len(got) != 1 {
		t.Errorf("无黑名单应原样返回, got %d", len(got))
	}
}

func TestPickStartRoundRobin(t *testing.T) {
	gw := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	gw.cfg.Strategy = "round-robin"
	tpls := []string{"a", "b", "c"}
	seen := map[int]bool{}
	for i := 0; i < 3; i++ {
		seen[gw.pickStart(tpls)] = true
	}
	if len(seen) != 3 {
		t.Errorf("轮转应覆盖 3 个起点, got %d", len(seen))
	}
}

func TestPickStartSticky(t *testing.T) {
	gw := NewGateway(&config.Config{}, monitor.New("", 10, 20), nil)
	gw.cfg.Strategy = "sticky"
	gw.lastGood = "b"
	if got := gw.pickStart([]string{"a", "b", "c"}); got != 1 {
		t.Errorf("sticky 应选 b(索引1), got %d", got)
	}
}
