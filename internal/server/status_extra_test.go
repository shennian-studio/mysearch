package server

// Status health 数据 + max64 补测。

import (
	"testing"
)

func TestStatusWithHealth(t *testing.T) {
	g, _ := newGateway(t)
	g.markFail("x-1", "x", "error")
	got := g.Status()
	h, ok := got["health"].(map[string]any)
	if !ok {
		t.Fatalf("health 应为 map, got %T", got["health"])
	}
	he, ok := h["x-1"].(map[string]any)
	if !ok {
		t.Fatalf("x-1 应有 entry, got %v", h)
	}
	if he["fails"].(int) < 1 {
		t.Errorf("fails 应 >=1, got %v", he["fails"])
	}
	if he["rate"].(int) < 0 || he["rate"].(int) > 100 {
		t.Errorf("rate 应在 0-100, got %v", he["rate"])
	}
	if got["templates"].(int) == 0 {
		t.Errorf("templates 应为 0（newGateway 默认空）")
	}
}

func TestMax64More(t *testing.T) {
	if max64(3, 5) != 5 {
		t.Error("max64(3,5) 应 5")
	}
	if max64(5, 3) != 5 {
		t.Error("max64(5,3) 应 5")
	}
	if max64(-1, 0) != 0 {
		t.Error("max64(-1,0) 应 0")
	}
}
