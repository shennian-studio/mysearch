package httptool

// httptool 补充测试：HTTPClient 访问器、SeedCookies 种 cookie、节流行为。

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPClientAccessor(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	hc := c.HTTPClient()
	if hc == nil {
		t.Fatal("HTTPClient 不应返回 nil")
	}
	if hc.Timeout != 30*time.Second {
		t.Errorf("默认超时 = %v, want 30s", hc.Timeout)
	}
}

func TestSeedCookies(t *testing.T) {
	var gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	c.SeedCookies(srv.URL, "a=1; b=2")

	resp, err := c.HTTPClient().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if gotCookie == "" {
		t.Error("种入的 cookie 应随请求发送")
	}
	if gotCookie == "" || (gotCookie != "a=1; b=2" && gotCookie != "b=2; a=1") {
		t.Errorf("cookie = %q", gotCookie)
	}
}

func TestSeedCookiesEmpty(t *testing.T) {
	c, _ := New(Config{})
	// 空字符串 / 空 header 不应 panic
	c.SeedCookies("https://example.com", "")
	c.SeedCookies("https://example.com", ";;;")
	c.SeedCookies("://bad-url", "a=1")
	c.SeedCookies("https://example.com", "novalue")
}

func TestThrottleNoDelayDoesNotWait(t *testing.T) {
	c, _ := New(Config{}) // Delay=0 → 不节流
	start := time.Now()
	c.Throttle()
	c.Throttle()
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Errorf("无节流配置不应等待，实际 %v", elapsed)
	}
}

func TestThrottleDelays(t *testing.T) {
	// 节流基准是"上次真实请求时间"（markRequest 在 Do 里更新），
	// 所以必须走真实请求路径才能观察到节流。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c, _ := New(Config{Delay: 150 * time.Millisecond, Jitter: 0})
	start := time.Now()
	for i := 0; i < 3; i++ {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	elapsed := time.Since(start)
	// 3 次请求：第 2、3 次各等 ~150ms → 总计 >= 250ms
	if elapsed < 250*time.Millisecond {
		t.Errorf("3 次请求应被节流（>=250ms），实际 %v", elapsed)
	}
}

func TestClientDefaults(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if c.cfg.UA != DefaultUA {
		t.Errorf("默认 UA = %q", c.cfg.UA)
	}
	if c.cfg.Timeout != 30*time.Second {
		t.Errorf("默认超时 = %v", c.cfg.Timeout)
	}
	if c.cfg.MaxBytes != 64<<20 {
		t.Errorf("默认 MaxBytes = %d", c.cfg.MaxBytes)
	}
}
