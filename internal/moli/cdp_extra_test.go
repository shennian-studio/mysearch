package moli

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ---- cdpFetchWithRecovery 自愈逻辑（mock CDPFetch/ClearCookies/ClearAllCookies）----

func TestCDPFetchNoCaptcha(t *testing.T) {
	orig := cdpFetchFnRaw
	defer func() { cdpFetchFnRaw = orig }()
	cdpFetchFnRaw = func(serveURL, rawURL string, o Opts) (string, error) {
		return "<html>ok</html>", nil
	}
	html, _, err := cdpFetchWithRecovery("http://127.0.0.1:9222", "https://example.com", Opts{})
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	if html != "<html>ok</html>" {
		t.Errorf("html = %q", html)
	}
}

func TestCDPFetchSelfHeal(t *testing.T) {
	origF, origC1, origC2 := cdpFetchFnRaw, clearCookiesFn, clearAllCookiesFn
	defer func() { cdpFetchFnRaw, clearCookiesFn, clearAllCookiesFn = origF, origC1, origC2 }()

	var calls int
	cdpFetchFnRaw = func(serveURL, rawURL string, o Opts) (string, error) {
		calls++
		if calls == 1 {
			return `<html><a href="/antispider">captcha</a></html>`, nil
		}
		return "<html>solved</html>", nil // 清 cookie 后成功
	}
	clearCookiesFn = func(serveURL, origin string) error { return nil }
	clearAllCookiesFn = func(serveURL string) error { return nil }

	html, _, err := cdpFetchWithRecovery("http://127.0.0.1:9222", "https://example.com", Opts{})
	if err != nil {
		t.Fatalf("自愈应成功: %v", err)
	}
	if html != "<html>solved</html>" {
		t.Errorf("html = %q", html)
	}
	if calls != 2 {
		t.Errorf("应重试一次, calls = %d", calls)
	}
}

func TestCDPFetchSelfHealFail(t *testing.T) {
	origF, origC1, origC2 := cdpFetchFnRaw, clearCookiesFn, clearAllCookiesFn
	defer func() { cdpFetchFnRaw, clearCookiesFn, clearAllCookiesFn = origF, origC1, origC2 }()

	cdpFetchFnRaw = func(serveURL, rawURL string, o Opts) (string, error) {
		return `<html><a href="/antispider">captcha</a></html>`, nil
	}
	clearCookiesFn = func(serveURL, origin string) error { return nil }
	clearAllCookiesFn = func(serveURL string) error { return nil }

	_, _, err := cdpFetchWithRecovery("http://127.0.0.1:9222", "https://example.com", Opts{})
	if err != ErrCaptcha {
		t.Errorf("自愈失败应返回 ErrCaptcha, got %v", err)
	}
}

func TestCDPFetchError(t *testing.T) {
	orig := cdpFetchFnRaw
	defer func() { cdpFetchFnRaw = orig }()
	cdpFetchFnRaw = func(serveURL, rawURL string, o Opts) (string, error) {
		return "", errors.New("cdp down")
	}
	if _, _, err := cdpFetchWithRecovery("http://127.0.0.1:9222", "https://example.com", Opts{}); err == nil {
		t.Error("CDP 失败应返回错误")
	}
}

// ---- SolveMetaRefresh（httptest 两段挑战）----

func TestSolveMetaRefresh(t *testing.T) {
	var passReq bool
	mux := http.NewServeMux()
	mux.HandleFunc("/challenge", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "cf=abc; path=/")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`<html><head><meta http-equiv="refresh" content="0;url=/pass"></head></html>`))
	})
	mux.HandleFunc("/pass", func(w http.ResponseWriter, r *http.Request) {
		passReq = true
		w.Header().Set("Set-Cookie", "sess=xyz; path=/")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("ok"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cookie, err := SolveMetaRefresh(srv.URL+"/challenge", "", "", "", "UA", 5*time.Second)
	if err != nil {
		t.Fatalf("SolveMetaRefresh 失败: %v", err)
	}
	if !passReq {
		t.Error("pass-challenge 未请求")
	}
	if cookie == "" || !strings.Contains(cookie, "cf=abc") || !strings.Contains(cookie, "sess=xyz") {
		t.Errorf("cookie = %q", cookie)
	}
}

func TestSolveMetaRefreshNotChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("<html>normal</html>"))
	}))
	defer srv.Close()
	if _, err := SolveMetaRefresh(srv.URL, "", "", "", "", time.Second); err == nil {
		t.Error("非挑战页应返回错误")
	}
}

func TestSolveMetaRefreshNetworkErr(t *testing.T) {
	if _, err := SolveMetaRefresh("http://127.0.0.1:1/x", "", "", "", "", time.Second); err == nil {
		t.Error("网络错误应返回错误")
	}
}
