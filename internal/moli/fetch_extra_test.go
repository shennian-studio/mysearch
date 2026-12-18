package moli

// Fetch 分流 + FetchWithCookie + SolveAndRefetch 测试（注入内部通道，避免真实 exec/CDP）。

import (
	"errors"
	"testing"

	"mysearch/internal/config"
)

// restoreFetchers 保存并恢复内部注入点。
func restoreFetchers(t *testing.T) {
	t.Helper()
	oc, of, oh := cdpFetchFn, cliFetchFn, fetchHTMLFn
	t.Cleanup(func() { cdpFetchFn, cliFetchFn, fetchHTMLFn = oc, of, oh })
}

func TestFetchCDPBranch(t *testing.T) {
	restoreFetchers(t)
	// 全局 mode=cdp → 走 CDP 分支
	old := config.Get()
	config.Set(&config.Config{Moli: config.MoliConfig{Mode: "cdp", URL: "http://127.0.0.1:9222"}})
	defer config.Set(old)

	called := false
	cdpFetchFn = func(serveURL, rawURL string, o Opts) (string, *ChallengeInfo, error) {
		called = true
		if serveURL != "http://127.0.0.1:9222" {
			t.Errorf("serveURL = %q", serveURL)
		}
		return "<html></html>", &ChallengeInfo{Kind: "none"}, nil
	}
	cliFetchFn = func(bin, rawURL string, o Opts, pool *CookiePool, key string) (string, *ChallengeInfo, error) {
		t.Error("CDP 模式不应走 CLI 分支")
		return "", nil, nil
	}
	if _, _, err := Fetch("moli", "https://example.com", Opts{}, NewCookiePool(), "k"); err != nil {
		t.Fatalf("Fetch 失败: %v", err)
	}
	if !called {
		t.Error("CDP 分支未被调用")
	}
}

func TestFetchCLIBranch(t *testing.T) {
	restoreFetchers(t)
	old := config.Get()
	config.Set(&config.Config{Moli: config.MoliConfig{Mode: "cli"}})
	defer config.Set(old)

	cliFetchFn = func(bin, rawURL string, o Opts, pool *CookiePool, key string) (string, *ChallengeInfo, error) {
		return "<html></html>", &ChallengeInfo{Kind: "none"}, nil
	}
	cdpFetchFn = func(serveURL, rawURL string, o Opts) (string, *ChallengeInfo, error) {
		t.Error("CLI 模式不应走 CDP 分支")
		return "", nil, nil
	}
	if _, _, err := Fetch("moli", "https://example.com", Opts{}, NewCookiePool(), "k"); err != nil {
		t.Fatalf("Fetch 失败: %v", err)
	}
}

func TestFetchCaptchaKind(t *testing.T) {
	restoreFetchers(t)
	old := config.Get()
	config.Set(&config.Config{Moli: config.MoliConfig{Mode: "cli"}})
	defer config.Set(old)

	cliFetchFn = func(bin, rawURL string, o Opts, pool *CookiePool, key string) (string, *ChallengeInfo, error) {
		return "<html>captcha</html>", &ChallengeInfo{Kind: "captcha"}, nil
	}
	_, _, err := Fetch("moli", "https://example.com", Opts{}, NewCookiePool(), "k")
	if err != ErrCaptcha {
		t.Errorf("challenge=captcha 应转 ErrCaptcha, got %v", err)
	}
}

func TestFetchCaptchaPage(t *testing.T) {
	restoreFetchers(t)
	old := config.Get()
	config.Set(&config.Config{Moli: config.MoliConfig{Mode: "cli"}})
	defer config.Set(old)

	cliFetchFn = func(bin, rawURL string, o Opts, pool *CookiePool, key string) (string, *ChallengeInfo, error) {
		// 命中强特征 /antispider（搜狗反爬跳转目标）
		return `<html><body><a href="/antispider">verify</a></body></html>`, nil, nil
	}
	_, _, err := Fetch("moli", "https://example.com", Opts{}, NewCookiePool(), "k")
	if err != ErrCaptcha {
		t.Errorf("验证码页应转 ErrCaptcha, got %v", err)
	}
}

func TestFetchWithCookiePool(t *testing.T) {
	restoreFetchers(t)
	pool := NewCookiePool()
	pool.Set("k", "abc=1", 0)
	var gotHeader []string
	fetchHTMLFn = func(bin, rawURL string, o Opts) (string, error) {
		gotHeader = o.Header
		return "<html></html>", nil
	}
	html, ch, err := FetchWithCookie("moli", "https://example.com", Opts{}, pool, "k")
	if err != nil {
		t.Fatalf("FetchWithCookie 失败: %v", err)
	}
	if html != "<html></html>" || ch != nil {
		t.Errorf("结果异常: %q/%+v", html, ch)
	}
	if len(gotHeader) == 0 || gotHeader[0] != "Cookie: abc=1" {
		t.Errorf("cookie 未注入: %v", gotHeader)
	}
}

func TestFetchWithCookieChallenge(t *testing.T) {
	restoreFetchers(t)
	fetchHTMLFn = func(bin, rawURL string, o Opts) (string, error) {
		return `<html><head><meta http-equiv="refresh" content="0;url=https://x.com/c"></head></html>`, nil
	}
	_, ch, err := FetchWithCookie("moli", "https://example.com", Opts{}, nil, "")
	if err != nil {
		t.Fatalf("失败: %v", err)
	}
	if ch == nil || ch.Kind != "metarefresh" {
		t.Errorf("应检测 metarefresh, got %+v", ch)
	}
}

func TestFetchHTMLFnError(t *testing.T) {
	restoreFetchers(t)
	fetchHTMLFn = func(bin, rawURL string, o Opts) (string, error) {
		return "", errors.New("fetch failed")
	}
	if _, _, err := FetchWithCookie("moli", "https://example.com", Opts{}, nil, ""); err == nil {
		t.Error("抓取失败应返回错误")
	}
}

func TestSolveAndRefetch(t *testing.T) {
	restoreFetchers(t)
	pool := NewCookiePool()
	var solved bool
	fetchHTMLFn = func(bin, rawURL string, o Opts) (string, error) {
		// 第二次调用带 cookie
		if len(o.Header) > 0 {
			return "<html>solved</html>", nil
		}
		return "<html>captcha</html>", nil
	}
	html, err := SolveAndRefetch("moli", "https://example.com", Opts{}, pool, "k", 0, func() (string, error) {
		solved = true
		return "sess=xyz", nil
	})
	if err != nil {
		t.Fatalf("SolveAndRefetch 失败: %v", err)
	}
	if html != "<html>solved</html>" {
		t.Errorf("重取结果 = %q", html)
	}
	if !solved {
		t.Error("solver 未被调用")
	}
	if c, ok := pool.Get("k"); !ok || c != "sess=xyz" {
		t.Errorf("pool 未写入: %q/%v", c, ok)
	}
}

func TestSolveAndRefetchSolverErr(t *testing.T) {
	restoreFetchers(t)
	_, err := SolveAndRefetch("moli", "https://example.com", Opts{}, nil, "k", 0, func() (string, error) {
		return "", errors.New("solve failed")
	})
	if err == nil {
		t.Error("solver 失败应返回错误")
	}
}

func TestInjectOrReplaceCookieExtra(t *testing.T) {
	got := InjectOrReplaceCookie([]string{"Cookie: a=1"}, "b=2")
	if len(got) != 1 || got[0] != "Cookie: b=2" {
		t.Errorf("替换失败: %v", got)
	}
	got2 := InjectOrReplaceCookie(nil, "b=2")
	if len(got2) != 1 || got2[0] != "Cookie: b=2" {
		t.Errorf("追加失败: %v", got2)
	}
}
