package httptool

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNewDefaults(t *testing.T) {
	c, err := New(Config{})
	if err != nil {
		t.Fatalf("New err: %v", err)
	}
	if c.cfg.UA == "" || c.cfg.Timeout != 30*time.Second || c.cfg.MaxBytes != 64<<20 {
		t.Errorf("默认兜底错: ua=%q timeout=%v max=%d", c.cfg.UA, c.cfg.Timeout, c.cfg.MaxBytes)
	}
}

func TestThrottleDisabledReturns(t *testing.T) {
	c, _ := New(Config{}) // Delay=0 不节流
	start := time.Now()
	c.Throttle()
	if elapsed := time.Since(start); elapsed > 20*time.Millisecond {
		t.Errorf("Delay=0 不应 sleep: %v", elapsed)
	}
}

func TestHTTPError(t *testing.T) {
	e := HTTPError{Code: 500}
	if !strings.Contains(e.Error(), "500") {
		t.Errorf("Error 应含 code: %q", e.Error())
	}
}

// cookie 往返：请求 set-cookie → SaveCookies → 新 client LoadCookies 恢复。
func TestCookieRoundTrip(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc123", Path: "/"})
	}))
	defer ts.Close()

	dir := t.TempDir()
	c, err := New(Config{CookieDir: dir})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := c.Get(ts.URL); err != nil {
		t.Fatalf("Get: %v", err)
	}
	c.SaveCookies(ts.URL)

	u, _ := url.Parse(ts.URL)
	if got := c.jar.Cookies(u); len(got) == 0 {
		t.Fatal("jar 应含 cookie")
	}

	// 新 client 从磁盘恢复
	c2, err := New(Config{CookieDir: dir})
	if err != nil {
		t.Fatalf("New2: %v", err)
	}
	if got := c2.jar.Cookies(u); len(got) == 0 || got[0].Value != "abc123" {
		t.Errorf("cookie 未恢复: %+v", got)
	}
}

func TestSaveCookiesNoDirNoop(t *testing.T) {
	c, _ := New(Config{})          // CookieDir 空
	c.SaveCookies("https://x.com") // 不应 panic
}
