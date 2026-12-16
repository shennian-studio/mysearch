package config

import "testing"

func TestProxyForHitDomain(t *testing.T) {
	w := WebFetchConfig{Proxy: "http://127.0.0.1:10020", ProxyDomains: []string{"github.com"}, DefaultMode: "proxy"}
	if got := w.ProxyFor("https://github.com/QuantumNous/new-api/pull/1"); got != w.Proxy {
		t.Errorf("命中主域名应走代理: %q", got)
	}
	// 子域名命中
	if got := w.ProxyFor("https://api.github.com/users/x"); got != w.Proxy {
		t.Errorf("子域名应走代理: %q", got)
	}
}

func TestProxyForMissFallback(t *testing.T) {
	// 未命中 + 兜底 proxy → 走代理
	w := WebFetchConfig{Proxy: "http://p:1", ProxyDomains: []string{"github.com"}, DefaultMode: "proxy"}
	if got := w.ProxyFor("https://example.com/x"); got != w.Proxy {
		t.Errorf("未命中兜底 proxy 应走代理: %q", got)
	}
	// 未命中 + 兜底 direct → 直连
	w.DefaultMode = "direct"
	if got := w.ProxyFor("https://example.com/x"); got != "" {
		t.Errorf("未命中兜底 direct 应直连: %q", got)
	}
}

func TestProxyForNoProxy(t *testing.T) {
	// 未配置代理 → 一律直连
	w := WebFetchConfig{ProxyDomains: []string{"github.com"}, DefaultMode: "proxy"}
	if got := w.ProxyFor("https://github.com/x"); got != "" {
		t.Errorf("空 proxy 应直连: %q", got)
	}
	if got := (&WebFetchConfig{}).ProxyFor("https://github.com/x"); got != "" {
		t.Errorf("nil 安全应直连")
	}
}

func TestProxyForBadURLAndCase(t *testing.T) {
	w := WebFetchConfig{Proxy: "http://p:1", ProxyDomains: []string{"GITHUB.COM"}, DefaultMode: "direct"}
	// 域名大小写不敏感（matches 里 ToLower）
	if got := w.ProxyFor("https://github.com/x"); got != w.Proxy {
		t.Errorf("大小写不敏感应命中: %q", got)
	}
	// 非法 URL → 未命中 → 兜底 direct → 直连
	if got := w.ProxyFor("://bad"); got != "" {
		t.Errorf("非法 URL 应直连: %q", got)
	}
}
