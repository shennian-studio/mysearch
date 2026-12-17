package ratelimit

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestAllowWithinBurst(t *testing.T) {
	l := New(Config{Enabled: true, Rate: 1, Burst: 5, EntryTTL: time.Minute})
	defer l.Close()
	for i := 0; i < 5; i++ {
		ok, _ := l.Allow("ip1")
		if !ok {
			t.Fatalf("第 %d 次应在突发容量内放行", i+1)
		}
	}
	ok, retry := l.Allow("ip1")
	if ok {
		t.Error("超出突发容量应拒绝")
	}
	if retry <= 0 {
		t.Error("拒绝时应给出正的重试等待时间")
	}
}

func TestAllowRefillsOverTime(t *testing.T) {
	l := New(Config{Enabled: true, Rate: 10, Burst: 1, EntryTTL: time.Minute})
	defer l.Close()
	if ok, _ := l.Allow("ip1"); !ok {
		t.Fatal("首次应放行")
	}
	if ok, _ := l.Allow("ip1"); ok {
		t.Fatal("桶空应拒绝")
	}
	// 等 150ms → 10/s 速率应补回至少 1 个令牌
	time.Sleep(150 * time.Millisecond)
	if ok, _ := l.Allow("ip1"); !ok {
		t.Error("等待后应恢复放行")
	}
}

func TestAllowIsPerKey(t *testing.T) {
	l := New(Config{Enabled: true, Rate: 1, Burst: 1, EntryTTL: time.Minute})
	defer l.Close()
	if ok, _ := l.Allow("ip1"); !ok {
		t.Fatal("ip1 首次应放行")
	}
	if ok, _ := l.Allow("ip2"); !ok {
		t.Error("不同客户端应独立计数（ip2 应放行）")
	}
	if ok, _ := l.Allow("ip1"); ok {
		t.Error("ip1 应已被限流")
	}
}

func TestDisabledAllowsAll(t *testing.T) {
	l := New(Config{Enabled: false, Rate: 1, Burst: 1})
	defer l.Close()
	for i := 0; i < 100; i++ {
		if ok, _ := l.Allow("ip1"); !ok {
			t.Fatal("未启用时限流不应拒绝")
		}
	}
}

func TestSemaphoreLimitsConcurrency(t *testing.T) {
	l := New(Config{Enabled: true, Rate: 100, Burst: 100, Semaphore: 2, SemaphoreTimeout: 100 * time.Millisecond, EntryTTL: time.Minute})
	defer l.Close()

	r1, ok := l.Acquire(context.Background())
	if !ok {
		t.Fatal("应获取到槽位 1")
	}
	r2, ok := l.Acquire(context.Background())
	if !ok {
		t.Fatal("应获取到槽位 2")
	}
	// 第三个应失败（并发已满 + 等待超时）
	if _, ok := l.Acquire(context.Background()); ok {
		t.Error("并发超限应获取失败")
	}
	r1()
	r2()
	// 释放后应能再获取
	r3, ok := l.Acquire(context.Background())
	if !ok {
		t.Error("释放后应能获取槽位")
	}
	r3()
}

func TestSemaphoreUnlimitedWhenZero(t *testing.T) {
	l := New(Config{Enabled: true, Rate: 100, Burst: 100, Semaphore: 0})
	defer l.Close()
	for i := 0; i < 50; i++ {
		r, ok := l.Acquire(context.Background())
		if !ok {
			t.Fatalf("Semaphore=0 时不应限制（第 %d 次）", i+1)
		}
		r()
	}
}

func TestReapRemovesIdleEntries(t *testing.T) {
	l := New(Config{Enabled: true, Rate: 1, Burst: 1, EntryTTL: 50 * time.Millisecond})
	defer l.Close()
	l.Allow("ip1")
	l.Allow("ip2")
	if n, _ := l.Stats(); n != 2 {
		t.Fatalf("活跃客户端数 = %d, want 2", n)
	}
	time.Sleep(120 * time.Millisecond)
	l.reap()
	if n, _ := l.Stats(); n != 0 {
		t.Errorf("空闲超时后活跃客户端数 = %d, want 0", n)
	}
}

func TestConcurrentAllowIsSafe(t *testing.T) {
	l := New(Config{Enabled: true, Rate: 1000, Burst: 1000, Semaphore: 10, EntryTTL: time.Minute})
	defer l.Close()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			l.Allow("shared")
			if r, ok := l.Acquire(context.Background()); ok {
				r()
			}
		}(i)
	}
	wg.Wait()
}

func TestDefaultConfigSane(t *testing.T) {
	c := DefaultConfig()
	if !c.Enabled {
		t.Error("默认应启用限流")
	}
	if c.Rate <= 0 || c.Burst <= 0 || c.EntryTTL <= 0 {
		t.Errorf("默认配置不合理: %+v", c)
	}
}
