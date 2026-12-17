// Package ratelimit 提供生产级的请求限流能力：
//
//   - Limiter：按客户端维度的令牌桶限流（速率 + 突发容量）
//   - Semaphore：全局并发上限（昂贵操作如 webfetch 起浏览器进程）
//   - IP 自动回收：长期不活跃的客户端条目过期清理，防止 map 无限增长
//
// 无外部依赖，纯标准库。
package ratelimit

import (
	"context"
	"sync"
	"time"
)

// Config 限流配置
type Config struct {
	// Enabled 总开关（false = 不限流）
	Enabled bool
	// Rate 每客户端每秒补充的令牌数（持续速率）
	Rate float64
	// Burst 桶容量（允许的突发请求数）
	Burst int
	// Semaphore 全局并发上限（0 = 不限）
	Semaphore int
	// SemaphoreTimeout 获取并发槽位的等待上限（0 = 不等待，立即失败）
	SemaphoreTimeout time.Duration
	// EntryTTL 客户端条目空闲多久后回收
	EntryTTL time.Duration
}

// DefaultConfig 返回默认配置：温和但有效的保护。
func DefaultConfig() Config {
	return Config{
		Enabled:          true,
		Rate:             2,                // 2 req/s ≈ 120 req/min
		Burst:            20,               // 允许 20 的突发
		Semaphore:        32,               // 全局并发 32
		SemaphoreTimeout: 5 * time.Second,  // 并发满时最多等 5s
		EntryTTL:         10 * time.Minute, // 10 分钟不活跃即回收
	}
}

// bucket 单个客户端的令牌桶
type bucket struct {
	tokens   float64
	lastFill time.Time
	lastSeen time.Time
}

// Limiter 多维限流器（按 key 限流 + 全局并发信号量）。
type Limiter struct {
	cfg Config

	mu      sync.Mutex
	buckets map[string]*bucket

	sem chan struct{}

	stopOnce sync.Once
	stop     chan struct{}
}

// New 创建限流器并启动后台清理协程。
func New(cfg Config) *Limiter {
	if cfg.Rate <= 0 {
		cfg.Rate = 1
	}
	if cfg.Burst <= 0 {
		cfg.Burst = 1
	}
	if cfg.EntryTTL <= 0 {
		cfg.EntryTTL = 10 * time.Minute
	}
	l := &Limiter{
		cfg:     cfg,
		buckets: make(map[string]*bucket),
		stop:    make(chan struct{}),
	}
	if cfg.Semaphore > 0 {
		l.sem = make(chan struct{}, cfg.Semaphore)
	}
	go l.reapLoop()
	return l
}

// Close 停止后台清理协程。
func (l *Limiter) Close() {
	l.stopOnce.Do(func() { close(l.stop) })
}

// Enabled 是否启用限流。
func (l *Limiter) Enabled() bool { return l != nil && l.cfg.Enabled }

// Allow 判断请求是否放行（不消耗并发槽位）。
// 返回是否放行与建议的重试等待时间。
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	if !l.Enabled() {
		return true, 0
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: float64(l.cfg.Burst), lastFill: now}
		l.buckets[key] = b
	}
	// 按经过时间补充令牌
	elapsed := now.Sub(b.lastFill).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.cfg.Rate
		if b.tokens > float64(l.cfg.Burst) {
			b.tokens = float64(l.cfg.Burst)
		}
		b.lastFill = now
	}
	b.lastSeen = now

	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	// 需等待的时间：补满 1 个令牌
	deficit := 1 - b.tokens
	wait := time.Duration(deficit / l.cfg.Rate * float64(time.Second))
	if wait < 0 {
		wait = 0
	}
	return false, wait
}

// Acquire 获取一个并发槽位；返回释放函数与是否成功。
// 并发满时按 SemaphoreTimeout 等待，超时则失败。
func (l *Limiter) Acquire(ctx context.Context) (release func(), ok bool) {
	if l == nil || l.sem == nil {
		return func() {}, true
	}
	if l.cfg.SemaphoreTimeout <= 0 {
		select {
		case l.sem <- struct{}{}:
			return l.release, true
		default:
			return nil, false
		}
	}
	timer := time.NewTimer(l.cfg.SemaphoreTimeout)
	defer timer.Stop()
	select {
	case l.sem <- struct{}{}:
		return l.release, true
	case <-ctx.Done():
		return nil, false
	case <-timer.C:
		return nil, false
	}
}

func (l *Limiter) release() {
	if l.sem != nil {
		<-l.sem
	}
}

// Stats 返回当前活跃客户端数与配置（可观测）。
func (l *Limiter) Stats() (clients int, cfg Config) {
	if l == nil {
		return 0, Config{}
	}
	l.mu.Lock()
	clients = len(l.buckets)
	l.mu.Unlock()
	return clients, l.cfg
}

// reapLoop 定期清理长期不活跃的客户端条目（防止 map 无限增长）。
func (l *Limiter) reapLoop() {
	interval := l.cfg.EntryTTL / 2
	if interval < time.Minute {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-ticker.C:
			l.reap()
		}
	}
}

// reap 清理空闲超时的条目。
func (l *Limiter) reap() {
	cutoff := time.Now().Add(-l.cfg.EntryTTL)
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, b := range l.buckets {
		if b.lastSeen.Before(cutoff) {
			delete(l.buckets, k)
		}
	}
}
