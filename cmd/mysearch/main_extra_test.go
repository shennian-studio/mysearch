package main

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeMoliServer 记录调用，模拟 moli serve 状态。
type fakeMoliServer struct {
	healthy      atomic.Bool
	restartErr   error
	enforceErr   error
	enforceAct   string
	restarts     atomic.Int32
	enforceCalls atomic.Int32
	mu           sync.Mutex
}

func (f *fakeMoliServer) Healthy() bool { return f.healthy.Load() }
func (f *fakeMoliServer) Restart() error {
	f.restarts.Add(1)
	return f.restartErr
}
func (f *fakeMoliServer) EnforceLimits() (string, error) {
	f.enforceCalls.Add(1)
	return f.enforceAct, f.enforceErr
}

// TestMoliServeMonitorRestartWhenUnhealthy 不健康 → 触发 Restart。
func TestMoliServeMonitorRestartWhenUnhealthy(t *testing.T) {
	f := &fakeMoliServer{}
	f.healthy.Store(false)
	done := make(chan struct{})
	go func() {
		moliServeMonitor(f, nil, 10*time.Millisecond)
		close(done)
	}()
	time.Sleep(60 * time.Millisecond)
	if f.restarts.Load() == 0 {
		t.Error("不健康应触发 Restart")
	}
	// 停止：无法直接停，靠 goroutine 泄漏可接受（短测）
}

// TestMoliServeMonitorHealthyEnforce 健康 → 调 EnforceLimits。
func TestMoliServeMonitorHealthyEnforce(t *testing.T) {
	f := &fakeMoliServer{}
	f.healthy.Store(true)
	f.enforceAct = "closed:1"
	done := make(chan struct{})
	go func() {
		moliServeMonitor(f, nil, 10*time.Millisecond)
		close(done)
	}()
	time.Sleep(60 * time.Millisecond)
	if f.enforceCalls.Load() == 0 {
		t.Error("健康应调 EnforceLimits")
	}
}

// TestMoliServeMonitorRestartError 不健康且 Restart 失败 → 不 panic。
func TestMoliServeMonitorRestartError(t *testing.T) {
	f := &fakeMoliServer{}
	f.healthy.Store(false)
	f.restartErr = errors.New("boom")
	go func() {
		moliServeMonitor(f, nil, 10*time.Millisecond)
	}()
	time.Sleep(60 * time.Millisecond)
	if f.restarts.Load() == 0 {
		t.Error("Restart 应被调用")
	}
}

// TestMoliServeMonitorDefaultInterval 零间隔回落 30s（不启动，只验证不 panic）。
func TestMoliServeMonitorDefaultInterval(t *testing.T) {
	f := &fakeMoliServer{}
	f.healthy.Store(true)
	// 不传 interval（0）→ 默认 30s，不阻塞；只测函数体接受 0 不 panic。
	// 用 goroutine 并立即返回（函数体内 ticker 不会触发）。
	go moliServeMonitor(f, nil, 0)
	time.Sleep(20 * time.Millisecond)
}
