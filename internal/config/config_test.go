package config

import "testing"

// TestEgressOfMultiNode 多节点池自动选活：失败节点被跳过，成功标记恢复。
func TestEgressOfMultiNode(t *testing.T) {
	c := &Config{ProxyPools: map[string]*ProxyPool{
		"multi": {Proxies: []string{"http://192.168.31.213:10007", "http://192.168.31.213:10012"}, IsActive: true},
	}}
	inst := &Instance{ID: "x-1", ProxyPool: "multi"}

	// 初始：取第一个（健康）
	p, _, _, _ := c.EgressOf(inst)
	if p != "http://192.168.31.213:10007" {
		t.Fatalf("初始应取第一个, got %q", p)
	}

	// 标记第一个失败 → 应跳去第二个
	MarkNodeFail("multi", "http://192.168.31.213:10007")
	p, _, _, _ = c.EgressOf(inst)
	if p != "http://192.168.31.213:10012" {
		t.Fatalf("失败后应取第二个, got %q", p)
	}

	// 恢复第一个 → 应回到第一个
	MarkNodeOK("multi", "http://192.168.31.213:10007")
	p, _, _, _ = c.EgressOf(inst)
	if p != "http://192.168.31.213:10007" {
		t.Fatalf("恢复后应取第一个, got %q", p)
	}

	// 全部失败 → 保底取第一个非空
	MarkNodeFail("multi", "http://192.168.31.213:10007")
	MarkNodeFail("multi", "http://192.168.31.213:10012")
	p, _, _, _ = c.EgressOf(inst)
	if p != "http://192.168.31.213:10007" {
		t.Fatalf("全失败应保底取第一个, got %q", p)
	}
}

// TestEgressOfSingleNode 单节点池保持原逻辑。
func TestEgressOfSingleNode(t *testing.T) {
	c := &Config{ProxyPools: map[string]*ProxyPool{
		"single": {ProxyURL: "http://192.168.31.213:10007", IsActive: true},
	}}
	inst := &Instance{ID: "x-2", ProxyPool: "single"}
	p, _, _, _ := c.EgressOf(inst)
	if p != "http://192.168.31.213:10007" {
		t.Fatalf("单节点应取 proxyUrl, got %q", p)
	}
	// 未配池 → 空（直连）
	inst2 := &Instance{ID: "x-3"}
	p, _, _, _ = c.EgressOf(inst2)
	if p != "" {
		t.Fatalf("无池应直连(空), got %q", p)
	}
}
