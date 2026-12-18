package provider

// strs / min 辅助补测。

import "testing"

func TestStrs(t *testing.T) {
	got := strs([]any{"a", 1, "", "b", nil, "c"})
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Errorf("strs 应过滤非字符串: %v", got)
	}
	if got := strs(nil); len(got) != 0 {
		t.Errorf("nil 应空: %v", got)
	}
}

func TestMin(t *testing.T) {
	if min(1, 2) != 1 || min(3, 2) != 2 || min(5, 5) != 5 {
		t.Error("min 边界错误")
	}
}
