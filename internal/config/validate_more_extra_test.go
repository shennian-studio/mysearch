package config

// Validate 剩余分支补测（strategy/aggregate/decay/confidence/max/webFetch/kind/实例缺 id）。

import (
	"testing"
)

func TestValidateMoreBranches(t *testing.T) {
	c := &Config{
		Port:               8788,
		Strategy:           "bad-strategy",
		AggregateTimeoutMs: -1,
		Default:            "bing",
		WebFetch:           WebFetchConfig{DefaultMode: "bogus", Proxy: "ftp://x"},
		Templates:          map[string]*Template{"bing": {Name: "bing", Type: "api", Kind: "moli", NoAuth: false, KeyURL: "ftp://k"}},
		Instances:          []*Instance{{ID: "", Template: "bing", Enabled: true}, {ID: "x-1", Template: "", Enabled: true}, {ID: "x-2", Template: "nope", Enabled: true}},
		ProxyPools:         map[string]*ProxyPool{},
		Search:             SearchConfig{DecayTauDays: -1, DecayWeight: -0.1, Confidence: ConfidenceConfig{Base: -1, Max: 999}},
	}
	res := c.Validate()
	if len(res.Errors) == 0 {
		t.Fatal("应报错")
	}
	// 关键错误应出现
	joined := ""
	for _, e := range res.Errors {
		joined += e + "|"
	}
	for _, want := range []string{"strategy", "aggregateTimeoutMs", "decayTauDays", "decayWeight", "confidence", "defaultMode", "缺少 id", "缺少 template"} {
		if !contains(joined, want) {
			t.Errorf("缺少错误 %q: %s", want, joined)
		}
	}
	if len(res.Warns) == 0 {
		t.Error("应产生警告（proxy/keyUrl/moli）")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
