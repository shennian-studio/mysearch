package monitor

import (
	"testing"
)

func TestRateLimitedCounters(t *testing.T) {
	m := New("", 10, 20)
	m.RecordRateLimited()
	m.RecordRateLimited()
	if m.RateLimitedCount() != 2 {
		t.Errorf("RateLimitedCount = %d, want 2", m.RateLimitedCount())
	}
}

func TestAuthFailureCounters(t *testing.T) {
	m := New("", 10, 20)
	m.RecordAuthFailure()
	if m.AuthFailureCount() != 1 {
		t.Errorf("AuthFailureCount = %d, want 1", m.AuthFailureCount())
	}
}

func TestMemoryInjected(t *testing.T) {
	orig := readProcStatusFn
	defer func() { readProcStatusFn = orig }()
	readProcStatusFn = func() (float64, float64, bool) {
		return 100.5, 200.5, true
	}
	m := New("", 10, 20)
	info := m.Memory()
	if info.RSSMB != 100.5 || info.HWMMB != 200.5 {
		t.Errorf("注入 RSS/HWM 未生效: %+v", info)
	}
	if info.AllocMB <= 0 {
		t.Errorf("AllocMB 应为正: %+v", info)
	}
}

func TestMemoryHistory(t *testing.T) {
	orig := readProcStatusFn
	defer func() { readProcStatusFn = orig }()
	readProcStatusFn = func() (float64, float64, bool) { return 1, 1, true }
	m := New("", 10, 20)
	m.Memory()
	m.Memory()
	h := m.MemoryHistory()
	if len(h) != 2 {
		t.Errorf("MemoryHistory 应 2 条, got %d", len(h))
	}
}

func TestMemoryHistoryTrim(t *testing.T) {
	orig := readProcStatusFn
	defer func() { readProcStatusFn = orig }()
	readProcStatusFn = func() (float64, float64, bool) { return 1, 1, true }
	m := New("", 10, 20) // maxMemSamples 小（20）
	for i := 0; i < 130; i++ {
		m.Memory()
	}
	h := m.MemoryHistory()
	if len(h) != 120 {
		t.Errorf("历史应裁剪到 120, got %d", len(h))
	}
}

func TestReadProcStatusReal(t *testing.T) {
	rss, hwm, ok := readProcStatus()
	if !ok {
		t.Skip("测试环境无 /proc/self/status")
	}
	if rss < 0 || hwm < 0 {
		t.Errorf("RSS/HWM 应为正: %v/%v", rss, hwm)
	}
}
