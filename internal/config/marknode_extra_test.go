package config

// MarkNodeOK / MarkNodeFail 空参数 + nodeHealthy 冷却补测。

import (
	"testing"
	"time"
)

func TestMarkNodeEmptyArgs(t *testing.T) {
	// 空参数 → 不 panic
	MarkNodeFail("", "http://x:1")
	MarkNodeFail("pool", "")
	MarkNodeOK("", "http://x:1")
	MarkNodeOK("pool", "")
}

func TestNodeHealthyCooldown(t *testing.T) {
	// 冷却期内不健康
	MarkNodeFail("hpool", "http://192.168.31.214:1")
	if nodeHealthy("http://192.168.31.214:1") {
		t.Error("失败后应不健康")
	}
	// 未知节点健康
	if !nodeHealthy("http://192.168.31.214:2") {
		t.Error("未知节点应健康")
	}
	// 冷却过期 → 健康（直接操作 data 过期）
	poolHealth.mu.Lock()
	if m := poolHealth.data["hpool"]; m != nil {
		m["http://192.168.31.214:1"] = nodeHealth{FailAt: time.Now().Add(-6 * time.Minute)}
	}
	poolHealth.mu.Unlock()
	if !nodeHealthy("http://192.168.31.214:1") {
		t.Error("冷却过期应健康")
	}
}
