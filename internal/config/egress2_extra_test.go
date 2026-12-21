package config

// EgressOf 池非活跃 + i.Proxy 分支补测。

import (
	"testing"
)

func TestEgressOfInactivePoolInstanceProxy(t *testing.T) {
	c := DefaultConfig()
	// 池存在但 IsActive=false → 走 i.Proxy
	c.ProxyPools = map[string]*ProxyPool{"p1": {IsActive: false, ProxyURL: "http://127.0.0.1:10000"}}
	i := &Instance{ID: "x-1", Template: "t", ProxyPool: "p1", Proxy: "http://192.168.31.214:10010"}
	proxy, _, _, _ := c.EgressOf(i)
	if proxy != "http://192.168.31.214:10010" {
		t.Errorf("池非活跃应走 i.Proxy, got %q", proxy)
	}
}

func TestEgressOfNoPoolNoProxy(t *testing.T) {
	c := DefaultConfig()
	c.ProxyPools = map[string]*ProxyPool{}
	i := &Instance{ID: "x-2", Template: "t", ProxyPool: "missing"}
	proxy, noProxy, _, _ := c.EgressOf(i)
	if proxy != "" {
		t.Errorf("无池无 Proxy 应空, got %q", proxy)
	}
	if noProxy != "" {
		t.Errorf("noProxy 应空, got %q", noProxy)
	}
}
