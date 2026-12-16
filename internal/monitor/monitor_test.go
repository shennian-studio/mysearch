package monitor

import (
	"path/filepath"
	"testing"
)

// 回归：counters.json 不存在时 Providers/Blocks 为 nil，首次 Record 曾 panic。
func TestRecordNoNilMapPanic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "counters.json") // 不存在
	m := New(path, 10, 20)
	m.Record(200, "sogou-moli-1") // 不应 panic
	m.Record(500, "so360-moli-1")
	o := m.Overview()
	if o.TotalRequests != 2 || o.SuccessCount != 1 || o.ErrorCount != 1 {
		t.Errorf("概览错: %+v", o)
	}
	if o.SuccessRate != 50 {
		t.Errorf("成功率应为 50: %v", o.SuccessRate)
	}
}

func TestProviderStats(t *testing.T) {
	m := New(filepath.Join(t.TempDir(), "c.json"), 10, 20)
	m.Record(200, "a")
	m.Record(200, "a")
	m.Record(500, "b")
	stats := m.ProviderStats()
	got := map[string]int{}
	for _, s := range stats {
		got[s.Name] = int(s.TotalRequests)
	}
	if got["a"] != 2 || got["b"] != 1 {
		t.Errorf("ProviderStats 错: %v", got)
	}
}

func TestStatusBlocksAggregate(t *testing.T) {
	m := New(filepath.Join(t.TempDir(), "c.json"), 10, 20)
	for i := 0; i < 3; i++ {
		m.Record(200, "a")
	}
	m.Record(500, "b")
	blocks := m.StatusBlocks()
	if len(blocks) == 0 {
		t.Fatal("应有块")
	}
	// 所有记录在同一 10 分钟块，块内 success=3 failure=1
	var ok, fail int64
	for _, b := range blocks {
		ok += b.Success
		fail += b.Failure
	}
	if ok != 3 || fail != 1 {
		t.Errorf("块聚合错: ok=%d fail=%d", ok, fail)
	}
}

// 持久化往返：Record 后新 Monitor 同路径加载，概览恢复。
func TestPersistRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "counters.json")
	m := New(path, 10, 20)
	m.Record(200, "sogou-moli-1")
	m.Record(200, "sogou-moli-1")
	m2 := New(path, 10, 20) // 模拟重启
	o := m2.Overview()
	if o.TotalRequests != 2 || o.SuccessCount != 2 {
		t.Errorf("持久化未恢复: %+v", o)
	}
	stats := m2.ProviderStats()
	if len(stats) == 0 || stats[0].TotalRequests != 2 {
		t.Errorf("provider 持久化未恢复: %+v", stats)
	}
}
