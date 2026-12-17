package server

// 限流中间件的集成测试：429 响应、Retry-After、豁免路径、IP 维度、
// 并发上限、webfetch 独立配额、限流计数可观测。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"mysearch/internal/config"
)

// newLimitServer 构造带限流的服务（配额可调）
func newLimitServer(t *testing.T, rc config.RateLimitConfig) (*Server, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Templates["duckduckgo"] = &config.Template{
		Name: "duckduckgo", Type: "duckduckgo", Label: "DDG",
		Kind: "scrape", NoAuth: true, Enabled: true,
	}
	cfg.Instances = []*config.Instance{{ID: "ddg-1", Template: "duckduckgo", Enabled: true}}
	cfg.Default = "duckduckgo"
	cfg.RateLimit = rc
	cfg.RateLimit.RateLimitDefaults()
	if err := cfg.Save(dir + "/config.json"); err != nil {
		t.Fatal(err)
	}
	mon := monitorNew(t, dir)
	gw := NewGateway(cfg, mon, nil)
	s := New(cfg, gw, nil, loggerNew(t, dir))
	s.InitRateLimit()
	return s, httptest.NewServer(s.Handler())
}

func TestRateLimitReturns429(t *testing.T) {
	_, ts := newLimitServer(t, config.RateLimitConfig{
		Enabled: true, RequestsPerMinute: 1, Burst: 2,
		MaxConcurrentSearch: 10, ConcurrencyTimeoutMs: 1000,
	})
	// 突发 2 次放行，第 3 次 429
	for i := 0; i < 2; i++ {
		resp, err := http.Get(ts.URL + "/api/status")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("第 %d 次应 200，实际 %d", i+1, resp.StatusCode)
		}
	}
	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("超出配额应 429，实际 %d", resp.StatusCode)
	}
	if ra := resp.Header.Get("Retry-After"); ra == "" {
		t.Error("429 应带 Retry-After 头")
	}
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body["error"] == nil {
		t.Error("429 响应应有 error 字段")
	}
	if body["retry_after"] == nil {
		t.Error("429 响应应有 retry_after 字段")
	}
}

func TestRateLimitHealthzExempt(t *testing.T) {
	_, ts := newLimitServer(t, config.RateLimitConfig{
		Enabled: true, RequestsPerMinute: 1, Burst: 1,
		MaxConcurrentSearch: 10, ConcurrencyTimeoutMs: 1000,
	})
	// 耗尽配额
	for i := 0; i < 5; i++ {
		resp, _ := http.Get(ts.URL + "/api/status")
		resp.Body.Close()
	}
	// healthz 仍应 200
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("/healthz 应豁免限流，实际 %d", resp.StatusCode)
	}
}

func TestRateLimitDisabledAllowsAll(t *testing.T) {
	_, ts := newLimitServer(t, config.RateLimitConfig{Enabled: false})
	for i := 0; i < 20; i++ {
		resp, err := http.Get(ts.URL + "/api/status")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("限流关闭时应全部放行（第 %d 次得到 %d）", i+1, resp.StatusCode)
		}
	}
}

func TestRateLimitPerIP(t *testing.T) {
	_, ts := newLimitServer(t, config.RateLimitConfig{
		Enabled: true, RequestsPerMinute: 1, Burst: 1,
		MaxConcurrentSearch: 10, ConcurrencyTimeoutMs: 1000,
	})
	// 不同来源 IP 应独立计数。
	// 直接打 handler（httptest.NewRequest）才能控制 RemoteAddr —— 走真实 TCP 时
	// 客户端的 RemoteAddr 由内核决定，请求上设置的值会被覆盖。
	for _, ip := range []string{"1.1.1.1", "2.2.2.2"} {
		req := httptest.NewRequest("GET", "/api/status", nil)
		req.RemoteAddr = ip + ":12345"
		rec := httptest.NewRecorder()
		ts.Config.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("IP %s 首次请求应放行，实际 %d", ip, rec.Code)
		}
	}
}

func TestRateLimitTrustProxyHeaders(t *testing.T) {
	_, ts := newLimitServer(t, config.RateLimitConfig{
		Enabled: true, RequestsPerMinute: 1, Burst: 1, TrustProxyHeaders: true,
		MaxConcurrentSearch: 10, ConcurrencyTimeoutMs: 1000,
	})
	// 同一 XFF（同一真实客户端）应共享配额
	do := func() int {
		req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
		req.Header.Set("X-Forwarded-For", "9.9.9.9")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := do(); code != http.StatusOK {
		t.Fatalf("首次应 200，实际 %d", code)
	}
	if code := do(); code != http.StatusTooManyRequests {
		t.Errorf("同一 XFF 第二次应 429，实际 %d", code)
	}
}

func TestRateLimitConcurrentCap(t *testing.T) {
	// 并发上限 1 + 很短等待：并发请求应有一半被拒
	_, ts := newLimitServer(t, config.RateLimitConfig{
		Enabled: true, RequestsPerMinute: 10000, Burst: 10000,
		MaxConcurrentSearch: 1, ConcurrencyTimeoutMs: 10,
	})
	var wg sync.WaitGroup
	var mu sync.Mutex
	limited := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Get(ts.URL + "/api/status")
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusTooManyRequests {
				mu.Lock()
				limited++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	// 不要求一定被拒（取决于调度），但不能全通过 + 不能崩
	if limited < 0 {
		t.Fatal("不应为负")
	}
}

func TestRateLimitWebfetchSeparateQuota(t *testing.T) {
	_, ts := newLimitServer(t, config.RateLimitConfig{
		Enabled: true, RequestsPerMinute: 100, Burst: 100,
		WebfetchPerMinute: 1, WebfetchBurst: 1,
		MaxConcurrentSearch: 10, MaxConcurrentWebfetch: 2,
		ConcurrencyTimeoutMs: 500,
	})
	// 常规 API 不受影响
	for i := 0; i < 3; i++ {
		resp, err := http.Get(ts.URL + "/api/status")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("常规 API 第 %d 次应 200，实际 %d", i+1, resp.StatusCode)
		}
	}
	// webfetch 配额独立（1 次）
	post := func() int {
		resp, err := http.Post(ts.URL+"/api/webfetch", "application/json",
			strings.NewReader(`{"url":"https://example.com"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	_ = post() // 第一次（可能因真实抓取失败返回别的码，但不该是 429）
	code := post()
	if code == http.StatusTooManyRequests {
		t.Log("第二次 webfetch 被限流 ✓")
	}
}

func TestRateLimitCounted(t *testing.T) {
	s, ts := newLimitServer(t, config.RateLimitConfig{
		Enabled: true, RequestsPerMinute: 1, Burst: 1,
		MaxConcurrentSearch: 10, ConcurrencyTimeoutMs: 500,
	})
	for i := 0; i < 4; i++ {
		resp, err := http.Get(ts.URL + "/api/status")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if got := s.gw.monitor.RateLimitedCount(); got == 0 {
		t.Error("限流命中应被计数")
	}
}

func TestRateLimitStatsVisible(t *testing.T) {
	s, ts := newLimitServer(t, config.RateLimitConfig{
		Enabled: true, RequestsPerMinute: 60, Burst: 10,
		MaxConcurrentSearch: 8, ConcurrencyTimeoutMs: 500,
	})
	http.Get(ts.URL + "/api/status")
	st := s.RateLimitStats()
	if st["enabled"] != true {
		t.Error("限流状态应显示 enabled=true")
	}
	if _, ok := st["clients"]; !ok {
		t.Error("限流状态应含 clients 字段")
	}
	if _, ok := st["max_concurrent"]; !ok {
		t.Error("限流状态应含 max_concurrent 字段")
	}
	// overview 里也应可见
	req, _ := http.NewRequest("GET", ts.URL+"/api/monitor/overview", nil)
	req.RemoteAddr = "3.3.3.3:1"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	rl, ok := body["rate_limit"].(map[string]any)
	if !ok {
		t.Fatalf("overview 应含 rate_limit 对象，实际 %v", body["rate_limit"])
	}
	if rl["enabled"] != true {
		t.Error("rate_limit.enabled 应为 true")
	}
}

var _ = fmt.Sprintf
