package config

import "time"

// RateLimitConfig 限流配置（生产防护：限制单客户端与全局并发）。
type RateLimitConfig struct {
	// Enabled 限流总开关。false = 完全不限流（不推荐对外暴露）。
	Enabled bool `json:"enabled"`
	// RequestsPerMinute 每客户端每分钟请求数（常规 API）。0 = 用默认 120。
	RequestsPerMinute int `json:"requestsPerMinute"`
	// Burst 突发容量：允许短时间内的连续请求数（令牌桶容量）。0 = 用默认 20。
	Burst int `json:"burst"`
	// WebfetchPerMinute 每客户端每分钟的 webfetch 次数（昂贵操作：每次起浏览器进程）。
	// 0 = 用默认 10。
	WebfetchPerMinute int `json:"webfetchPerMinute"`
	// WebfetchBurst webfetch 的突发容量。0 = 用默认 3。
	WebfetchBurst int `json:"webfetchBurst"`
	// MaxConcurrentSearch 全局并发搜索数（0 = 用默认 8）。
	MaxConcurrentSearch int `json:"maxConcurrentSearch"`
	// MaxConcurrentWebfetch 全局并发 webfetch 数（0 = 用默认 2）。
	// 这是最硬的保护：webfetch 每个都起一个 moli 浏览器进程。
	MaxConcurrentWebfetch int `json:"maxConcurrentWebfetch"`
	// ConcurrencyTimeoutMs 等待并发槽位的上限（毫秒）。0 = 用默认 5000。
	ConcurrencyTimeoutMs int `json:"concurrencyTimeoutMs"`
	// TrustProxyHeaders 信任 X-Forwarded-For 取客户端 IP。
	// ⚠️ 仅在服务确实位于反向代理（nginx/caddy）之后时开启；
	//    直接暴露时开启等于让客户端伪造 IP 绕过限流。
	TrustProxyHeaders bool `json:"trustProxyHeaders"`
	// EntryTTLSec 客户端限流条目的空闲回收秒数（防止 map 无限增长）。0 = 用默认 600。
	EntryTTLSec int `json:"entryTTLSec"`
}

// RateLimitDefaults 返回各字段默认值。
func (c *RateLimitConfig) RateLimitDefaults() {
	if c.RequestsPerMinute <= 0 {
		c.RequestsPerMinute = 120
	}
	if c.Burst <= 0 {
		c.Burst = 20
	}
	if c.WebfetchPerMinute <= 0 {
		c.WebfetchPerMinute = 10
	}
	if c.WebfetchBurst <= 0 {
		c.WebfetchBurst = 3
	}
	if c.MaxConcurrentSearch <= 0 {
		c.MaxConcurrentSearch = 8
	}
	if c.MaxConcurrentWebfetch <= 0 {
		c.MaxConcurrentWebfetch = 2
	}
	if c.ConcurrencyTimeoutMs <= 0 {
		c.ConcurrencyTimeoutMs = 5000
	}
	if c.EntryTTLSec <= 0 {
		c.EntryTTLSec = 600
	}
}

// RatePerSecond 常规 API 的每秒令牌速率。
func (c *RateLimitConfig) RatePerSecond() float64 {
	if c.RequestsPerMinute <= 0 {
		return 2
	}
	return float64(c.RequestsPerMinute) / 60
}

// WebfetchRatePerSecond webfetch 的每秒令牌速率。
func (c *RateLimitConfig) WebfetchRatePerSecond() float64 {
	if c.WebfetchPerMinute <= 0 {
		return 10.0 / 60
	}
	return float64(c.WebfetchPerMinute) / 60
}

// ConcurrencyTimeout 并发槽位等待上限。
func (c *RateLimitConfig) ConcurrencyTimeout() time.Duration {
	return time.Duration(c.ConcurrencyTimeoutMs) * time.Millisecond
}

// EntryTTL 客户端条目空闲回收时间。
func (c *RateLimitConfig) EntryTTL() time.Duration {
	return time.Duration(c.EntryTTLSec) * time.Second
}
