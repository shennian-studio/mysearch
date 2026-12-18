package server

// sanitizePoolName 分支补测。

import "testing"

func TestSanitizePoolNameMore(t *testing.T) {
	// 空 → pool
	if got := sanitizePoolName(""); got != "pool" {
		t.Errorf("空应 pool, got %q", got)
	}
	// 纯符号 → pool
	if got := sanitizePoolName("!!!@@@"); got != "pool" {
		t.Errorf("纯符号应 pool, got %q", got)
	}
	// 符号折叠为 _
	if got := sanitizePoolName("a.b-c"); got != "a_b-c" {
		t.Errorf("应折叠为 a_b-c, got %q", got)
	}
	// CJK 保留
	if got := sanitizePoolName("出口_中国"); got != "出口_中国" {
		t.Errorf("应保留中文, got %q", got)
	}
	// 48 限长
	long := ""
	for i := 0; i < 60; i++ {
		long += "x"
	}
	if got := sanitizePoolName(long); len([]rune(got)) != 48 {
		t.Errorf("应限长 48, got %d", len([]rune(got)))
	}
}
