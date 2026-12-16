package moli

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCookiePoolSetGetDelete(t *testing.T) {
	p := NewCookiePool()
	p.Set("k", "c=1", 0) // ttl<=0 不过期
	if c, ok := p.Get("k"); !ok || c != "c=1" {
		t.Fatalf("Get 应命中: %q %v", c, ok)
	}
	if _, ok := p.Get("missing"); ok {
		t.Fatal("不存在的 key 不应命中")
	}
	p.Delete("k")
	if _, ok := p.Get("k"); ok {
		t.Fatal("Delete 后不应命中")
	}
}

func TestCookiePoolExpiry(t *testing.T) {
	p := NewCookiePool()
	p.Set("k", "c=1", -time.Second) // ttl<=0 → 不过期
	if c, ok := p.Get("k"); !ok || c != "c=1" {
		t.Fatal("ttl<=0 应视为不过期")
	}
	p.Set("k2", "c=2", time.Millisecond)
	time.Sleep(5 * time.Millisecond)
	if _, ok := p.Get("k2"); ok {
		t.Fatal("过期后不应命中")
	}
}

func TestCookiePoolSaveLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ck.json")
	p := NewCookiePool()
	p.Set("a", "c=1", 0)
	if err := p.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	p2 := NewCookiePool()
	p2.Set("a", "other", 0) // 已存在，Load 不应覆盖
	if err := p2.Load(path); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c, _ := p2.Get("a"); c != "other" {
		t.Fatal("Load 不覆盖已存在的未过期条目")
	}
	if err := p2.Load(filepath.Join(dir, "nope.json")); err != nil {
		t.Fatal("不存在的文件 Load 应返回 nil")
	}
}

func TestSetMaxConcurrent(t *testing.T) {
	SetMaxConcurrent(3)
	if MaxConcurrent() != 3 {
		t.Fatalf("上限应为 3, got %d", MaxConcurrent())
	}
	acquire()
	acquire()
	acquire()
	// 满 3 个：再 acquire 应阻塞（不立即完成）
	done := make(chan struct{})
	go func() { acquire(); release(); close(done) }()
	select {
	case <-done:
		t.Fatal("并发满时 acquire 不应立即完成（应阻塞）")
	case <-time.After(300 * time.Millisecond):
		// 阻塞正确
	}
	release() // 释放一个空位，让阻塞的 goroutine 完成
	<-done
	release()
	release()
	SetMaxConcurrent(0) // 不限
	if MaxConcurrent() != 0 {
		t.Fatalf("0 应表示不限, got %d", MaxConcurrent())
	}
	// 不限时 acquire/release 直接返回
	acquire()
	release()
}

func TestInjectOrReplaceCookie(t *testing.T) {
	h := InjectOrReplaceCookie([]string{"User-Agent: x"}, "c=1")
	if len(h) != 2 || h[1] != "Cookie: c=1" {
		t.Fatalf("无 Cookie 时应追加: %v", h)
	}
	h = InjectOrReplaceCookie([]string{"Cookie: old", "UA: y"}, "c=2")
	if h[0] != "Cookie: c=2" {
		t.Fatalf("有 Cookie 时应替换: %v", h)
	}
}
