package server

import (
	"net"
	"net/http"
	"strconv"
	"strings"

	"mysearch/internal/ratelimit"
)

// 限流分层：不同端点用不同配额。
//
//	常规 API：每客户端 requestsPerMinute + 全局并发 maxConcurrentSearch
//	昂贵 API（webfetch）：更严的每客户端配额 + 更小的全局并发（每次起浏览器进程）
type limitClass int

const (
	limitNormal limitClass = iota
	limitWebfetch
	limitNone // 豁免（healthz）
)

// rateLimitMiddleware 请求限流中间件。
//
// 生产要点：
//   - 429 + Retry-After 头，客户端知道何时重试（不是硬拒绝）
//   - 客户端维度取 RemoteAddr；只有显式信任代理时才读 X-Forwarded-For
//     （直接暴露时信任 XFF = 允许伪造 IP 绕过限流）
//   - healthz 豁免（探活不该被限流）
func (s *Server) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.limiter == nil || !s.limiter.Enabled() {
			next.ServeHTTP(w, r)
			return
		}
		class := s.limitClassOf(r.URL.Path)
		if class == limitNone {
			next.ServeHTTP(w, r)
			return
		}

		key := s.clientKey(r)
		limiter := s.limiter
		if class == limitWebfetch {
			limiter = s.webfetchLimiter
		}
		if limiter == nil {
			next.ServeHTTP(w, r)
			return
		}

		// 1) 每客户端速率限制（令牌桶）
		ok, retryAfter := limiter.Allow(key)
		if !ok {
			s.countRateLimited()
			w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
			jsonResp(w, http.StatusTooManyRequests, map[string]any{
				"error":       "rate limit exceeded",
				"retry_after": int(retryAfter.Seconds()) + 1,
			})
			return
		}

		// 2) 全局并发限制（该类别的 Semaphore；webfetch 类别最严）
		release, acquired := limiter.Acquire(r.Context())
		if !acquired {
			s.countRateLimited()
			w.Header().Set("Retry-After", "1")
			jsonResp(w, http.StatusTooManyRequests, map[string]any{
				"error": "too many concurrent requests",
				"hint":  "服务端并发已满，稍后重试",
			})
			return
		}
		defer release()

		next.ServeHTTP(w, r)
	})
}

// limitClassOf 判定端点所属限流层级。
func (s *Server) limitClassOf(path string) limitClass {
	if path == "/healthz" {
		return limitNone
	}
	// webfetch 昂贵：每次起一个 moli 浏览器进程
	if path == "/api/webfetch" {
		return limitWebfetch
	}
	return limitNormal
}

// clientKey 取客户端标识（限流维度）。
func (s *Server) clientKey(r *http.Request) string {
	if s.cfg != nil && s.cfg.RateLimit.TrustProxyHeaders {
		// 仅当明确信任代理时才读 X-Forwarded-For（取第一跳 = 原始客户端）
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
				return "xff:" + first
			}
		}
		if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
			return "xff:" + xr
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// countRateLimited 记录限流命中次数。
func (s *Server) countRateLimited() {
	if s.gw != nil && s.gw.monitor != nil {
		s.gw.monitor.RecordRateLimited()
	}
}

// InitRateLimit 初始化限流器（由 main 在建服时调用）。
func (s *Server) InitRateLimit() {
	if s.cfg == nil {
		return
	}
	rc := s.cfg.RateLimit
	if !rc.Enabled {
		return
	}
	s.limiter = ratelimit.New(ratelimit.Config{
		Enabled:          true,
		Rate:             rc.RatePerSecond(),
		Burst:            rc.Burst,
		Semaphore:        rc.MaxConcurrentSearch,
		SemaphoreTimeout: rc.ConcurrencyTimeout(),
		EntryTTL:         rc.EntryTTL(),
	})
	s.webfetchLimiter = ratelimit.New(ratelimit.Config{
		Enabled:          true,
		Rate:             rc.WebfetchRatePerSecond(),
		Burst:            rc.WebfetchBurst,
		Semaphore:        rc.MaxConcurrentWebfetch,
		SemaphoreTimeout: rc.ConcurrencyTimeout(),
		EntryTTL:         rc.EntryTTL(),
	})
}

// RateLimitStats 返回限流状态（可观测：活跃客户端数、当前配置）。
func (s *Server) RateLimitStats() map[string]any {
	out := map[string]any{"enabled": s.limiter != nil && s.limiter.Enabled()}
	if s.limiter != nil {
		clients, cfg := s.limiter.Stats()
		out["clients"] = clients
		out["rate_per_sec"] = cfg.Rate
		out["burst"] = cfg.Burst
		out["max_concurrent"] = cfg.Semaphore
	}
	if s.webfetchLimiter != nil {
		clients, cfg := s.webfetchLimiter.Stats()
		out["webfetch_clients"] = clients
		out["webfetch_rate_per_sec"] = cfg.Rate
		out["webfetch_max_concurrent"] = cfg.Semaphore
	}
	return out
}
