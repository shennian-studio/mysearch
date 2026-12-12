package monitor

import (
	"path/filepath"
	"testing"
)

// 回归：counters 文件不存在时 Providers/Blocks 为 nil，首次 Record 会 panic
func TestRecordWithoutExistingFile(t *testing.T) {
	dir := t.TempDir()
	m := New(filepath.Join(dir, "counters.json"), 10, 20)
	m.Record(200, "test-provider")
	m.Record(500, "other-provider")

	if got := m.Overview().TotalRequests; got != 2 {
		t.Errorf("total requests = %d, want 2", got)
	}
	if got := m.Overview().SuccessCount; got != 1 {
		t.Errorf("success = %d, want 1", got)
	}
}

func TestRecordPersistsAndReloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "counters.json")
	m1 := New(path, 10, 20)
	m1.Record(200, "p1")

	m2 := New(path, 10, 20)
	if got := m2.Overview().TotalRequests; got != 1 {
		t.Errorf("reloaded total = %d, want 1", got)
	}
	m2.Record(200, "p1")
	if got := m2.Overview().TotalRequests; got != 2 {
		t.Errorf("after second record total = %d, want 2", got)
	}
}
