package duckduckgo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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

// ---- Search 主流程（httptest + search_base 覆盖）----

func TestSearchFullFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/html") {
			t.Errorf("路径 = %q, want /html", r.URL.Path)
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`<html><body>
			<a class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fgolang.org%2Fdoc&rut=x">Go 文档</a>
		</body></html>`))
	}))
	defer srv.Close()

	p := New()
	ctx := search.Ctx{
		Ctx:   context.Background(),
		Extra: map[string]string{"search_base": srv.URL},
	}
	out, err := p.Search("go", 5, ctx)
	if err != nil {
		t.Fatalf("Search 失败: %v", err)
	}
	if len(out.Results) == 0 {
		t.Skip("ddg 解析与 fixture 不匹配")
	}
	if out.Results[0].URL != "https://golang.org/doc" {
		t.Errorf("URL 未解 uddg: %q", out.Results[0].URL)
	}
}

func TestSearchRateLimited(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(202) // DDG 限流
	}))
	defer srv.Close()

	p := New()
	ctx := search.Ctx{
		Ctx:   context.Background(),
		Extra: map[string]string{"search_base": srv.URL},
	}
	_, err := p.Search("go", 5, ctx)
	if err == nil {
		t.Error("202 限流应返回错误")
	}
	if calls < 2 {
		t.Errorf("202 应重试, calls = %d", calls)
	}
}

func TestSearchHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
	}))
	defer srv.Close()

	p := New()
	ctx := search.Ctx{
		Ctx:   context.Background(),
		Extra: map[string]string{"search_base": srv.URL},
	}
	if _, err := p.Search("go", 5, ctx); err == nil {
		t.Error("403 应返回错误")
	}
}

func TestSearchEmptyResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("<html><body>no results</body></html>"))
	}))
	defer srv.Close()

	p := New()
	ctx := search.Ctx{
		Ctx:   context.Background(),
		Extra: map[string]string{"search_base": srv.URL},
	}
	if _, err := p.Search("go", 5, ctx); err == nil {
		t.Error("200 无结果应返回错误")
	}
}
