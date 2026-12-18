package duckduckgo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/search"
)

func TestFetchHTMLSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("UA 未设置")
		}
		w.Header().Set("Set-Cookie", "dc=abc; path=/")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("<html>ok</html>"))
	}))
	defer srv.Close()

	p := New()
	ctx := search.Ctx{Ctx: context.Background()}
	body, status, err := p.fetchHTML(srv.Client(), ctx, srv.URL, "k")
	if err != nil {
		t.Fatalf("fetchHTML 失败: %v", err)
	}
	if status != 200 || body != "<html>ok</html>" {
		t.Errorf("结果异常: status=%d body=%q", status, body)
	}
}

func TestFetchHTMLWithCookie(t *testing.T) {
	var gotCookie string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	p := New()
	p.pool.Set("k", "dc=xyz", 0)
	if _, _, err := p.fetchHTML(srv.Client(), search.Ctx{Ctx: context.Background()}, srv.URL, "k"); err != nil {
		t.Fatalf("fetchHTML 失败: %v", err)
	}
	if gotCookie != "dc=xyz" {
		t.Errorf("cookie 未注入: %q", gotCookie)
	}
}

func TestFetchHTMLError(t *testing.T) {
	// 不可达端口
	p := New()
	if _, _, err := p.fetchHTML(http.DefaultClient, search.Ctx{}, "http://127.0.0.1:1/x", "k"); err == nil {
		t.Error("连接失败应返回错误")
	}
}

func TestJoinCookies(t *testing.T) {
	cs := []*http.Cookie{{Name: "a", Value: "1"}, {Name: "b", Value: "2"}}
	got := joinCookies(cs)
	if got != "a=1; b=2" {
		t.Errorf("joinCookies = %q", got)
	}
	if joinCookies(nil) != "" {
		t.Errorf("空 cookie 应返回空串")
	}
}
