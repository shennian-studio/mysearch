package config

// EgressOf local 节点/空池/单节点 local 分支补测。

import (
	"testing"
)

func TestEgressOfLocalNode(t *testing.T) {
	// 多节点含 local → 直连 ""（用唯一池名避免其他测试的节点健康状态污染）
	c := &Config{ProxyPools: map[string]*ProxyPool{
		"multi_local_test": {Proxies: []string{"http://192.168.31.214:10007", "http://127.0.0.1:7890"}, IsActive: true},
	}}
	inst := &Instance{ID: "x-1", ProxyPool: "multi_local_test", IPFamily: "ipv6"}
	p, _, fam, _ := c.EgressOf(inst)
	if p != "http://192.168.31.214:10007" {
		t.Errorf("第一非 local 应返回, got %q", p)
	}
	if fam != "ipv6" {
		t.Errorf("IPFamily = %q", fam)
	}
}

func TestEgressOfEmptyPool(t *testing.T) {
	// 多节点池但 Proxies 空 → 单节点逻辑（ProxyURL）
	c := &Config{ProxyPools: map[string]*ProxyPool{
		"multi": {Proxies: nil, ProxyURL: "http://192.168.31.213:10007", IsActive: true},
	}}
	inst := &Instance{ID: "x-1", ProxyPool: "multi"}
	p, _, _, _ := c.EgressOf(inst)
	if p != "http://192.168.31.213:10007" {
		t.Errorf("空 Proxies 应走 ProxyURL, got %q", p)
	}
}

func TestEgressOfLocalSingle(t *testing.T) {
	// 单节点 local → 直连 ""
	c := &Config{ProxyPools: map[string]*ProxyPool{
		"local": {ProxyURL: "local:direct", IsActive: true},
	}}
	inst := &Instance{ID: "x-1", ProxyPool: "local"}
	p, _, _, _ := c.EgressOf(inst)
	if p != "" {
		t.Errorf("local 单节点应直连, got %q", p)
	}
}

func TestEgressOfNilInstance(t *testing.T) {
	c := &Config{}
	p, _, _, _ := c.EgressOf(nil)
	if p != "" {
		t.Errorf("nil instance 应空, got %q", p)
	}
}
