package search

// 核心工具函数与 HTTP 通道测试。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStripTags(t *testing.T) {
	cases := []struct{ in, want string }{
		{"<b>粗体</b>", "粗体"},
		{"<script>alert(1)</script>文本", "alert(1) 文本"}, // 标签替换为空格再压空白
		{"纯文本", "纯文本"},
		{"<a href='x'>链接</a>", "链接"},
	}
	for _, c := range cases {
		if got := StripTags(c.in); got != c.want {
			t.Errorf("StripTags(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDisplayURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://golang.org/doc/page", "golang.org/doc/page"},
		{"https://golang.org", "golang.org"},
		{"http://a.com/b?c=d", "a.com/b"},
		{"", ""},
	}
	for _, c := range cases {
		if got := DisplayURL(c.in); got != c.want {
			t.Errorf("DisplayURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMakeResult(t *testing.T) {
	r := MakeResult("标题", "https://example.com/path", "摘要", "bing", 3)
	if r.Title != "标题" || r.URL != "https://example.com/path" || r.Snippet != "摘要" {
		t.Errorf("字段异常: %+v", r)
	}
	if r.Engine != "bing" {
		t.Errorf("engine = %q", r.Engine)
	}
	if r.Position != 4 {
		t.Errorf("position = %d, want 4（idx+1，1-based）", r.Position)
	}
	if r.DisplayURL != "example.com/path" {
		t.Errorf("display_url = %q", r.DisplayURL)
	}
}

func TestMakeResultEmptyURL(t *testing.T) {
	r := MakeResult("标题", "", "摘要", "local", 0)
	if r.URL != "" {
		t.Errorf("URL = %q, want 空", r.URL)
	}
	if r.DisplayURL != "" {
		t.Errorf("display_url = %q, want 空", r.DisplayURL)
	}
}

func TestUnwrapGoogleURL(t *testing.T) {
	// Google 跳转链接应解出真实 URL
	g := "https://www.google.com/url?q=https%3A%2F%2Fexample.com%2Fpage&sa=U"
	if got := UnwrapGoogleURL(g); got != "https://example.com/page" {
		t.Errorf("UnwrapGoogleURL = %q", got)
	}
	// 非 Google 链接原样返回
	if got := UnwrapGoogleURL("https://other.com/x"); got != "https://other.com/x" {
		t.Errorf("UnwrapGoogleURL = %q", got)
	}
}

func TestDeduplicate(t *testing.T) {
	in := []Result{
		{Title: "A", URL: "https://a.com"},
		{Title: "B", URL: "https://b.com"},
		{Title: "A2", URL: "https://a.com"}, // 同 URL
		{Title: "A3", URL: "https://a.com"}, // 同 URL
	}
	out := Deduplicate(in)
	if len(out) != 2 {
		t.Errorf("去重后应有 2 条，实际 %d: %+v", len(out), out)
	}
	// 保留首条
	if out[0].Title != "A" {
		t.Errorf("应保留首条，实际 %q", out[0].Title)
	}
}

func TestDeduplicateEmpty(t *testing.T) {
	if got := Deduplicate(nil); len(got) != 0 {
		t.Errorf("nil 应返回空，实际 %d", len(got))
	}
}

func TestSearchBase(t *testing.T) {
	// 默认值
	ctx := Ctx{Extra: map[string]string{}}
	if got := SearchBase(ctx, "https://official"); got != "https://official" {
		t.Errorf("SearchBase = %q", got)
	}
	// 覆盖值（去尾斜杠）
	ctx.Extra["search_base"] = "https://mirror.example.com/"
	if got := SearchBase(ctx, "https://official"); got != "https://mirror.example.com" {
		t.Errorf("SearchBase 覆盖 = %q", got)
	}
	// 空值回退
	ctx.Extra["search_base"] = "  "
	if got := SearchBase(ctx, "https://official"); got != "https://official" {
		t.Errorf("SearchBase 空值 = %q", got)
	}
}

func TestFetchText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != "" {
			t.Errorf("referer = %q", r.Header.Get("Referer"))
		}
		_, _ = w.Write([]byte("响应正文"))
	}))
	defer srv.Close()
	hc, err := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	if err != nil {
		t.Fatal(err)
	}
	got, err := FetchText(hc, Ctx{Ctx: context.Background()}, srv.URL, "")
	if err != nil {
		t.Fatalf("FetchText 失败: %v", err)
	}
	if got != "响应正文" {
		t.Errorf("FetchText = %q", got)
	}
}

func TestFetchTextReferer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != "https://ref.example" {
			t.Errorf("referer = %q, want https://ref.example", r.Header.Get("Referer"))
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	hc, _ := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	if _, err := FetchText(hc, Ctx{Ctx: context.Background()}, srv.URL, "https://ref.example"); err != nil {
		t.Fatal(err)
	}
}

func TestFetchTextHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()
	hc, _ := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	if _, err := FetchText(hc, Ctx{Ctx: context.Background()}, srv.URL, ""); err == nil {
		t.Error("HTTP 500 应返回错误")
	}
}

func TestFetchJSONStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
	}))
	defer srv.Close()
	hc, _ := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	body, status, err := FetchJSON(hc, Ctx{Ctx: context.Background()}, srv.URL, "GET", "", "", nil, nil)
	if err != nil {
		t.Fatalf("FetchJSON 失败: %v", err)
	}
	if status != 403 {
		t.Errorf("status = %d, want 403", status)
	}
	if !strings.Contains(string(body), "forbidden") {
		t.Errorf("body = %q", body)
	}
}

func TestFetchJSONWithAuthHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	hc, _ := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	if _, _, err := FetchJSON(hc, Ctx{Ctx: context.Background()}, srv.URL, "GET", "Authorization", "Bearer tok", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestFetchForm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		_ = r.ParseForm()
		if r.PostForm.Get("q") != "golang" {
			t.Errorf("表单 q = %q", r.PostForm.Get("q"))
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	hc, _ := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	got, err := FetchForm(hc, Ctx{Ctx: context.Background()}, srv.URL, map[string][]string{"q": {"golang"}})
	if err != nil {
		t.Fatalf("FetchForm 失败: %v", err)
	}
	if got != "ok" {
		t.Errorf("FetchForm = %q", got)
	}
}

func TestNewHTTPClientWithTimeout(t *testing.T) {
	hc, err := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 1234})
	if err != nil {
		t.Fatal(err)
	}
	if hc == nil || hc.Timeout != 1234*time.Millisecond {
		t.Errorf("超时设置异常: %v", hc)
	}
}

func TestNewHTTPClientInvalidProxy(t *testing.T) {
	// 非法代理 URL 应报错
	_, err := NewHTTPClient(Ctx{
		Ctx:    context.Background(),
		Egress: Egress{Proxy: "://bad-url"},
	})
	if err == nil {
		t.Error("非法代理应报错")
	}
}

func TestNewPlainHTTPClient(t *testing.T) {
	hc, err := NewPlainHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 2000})
	if err != nil {
		t.Fatal(err)
	}
	if hc.Timeout != 2000*time.Millisecond {
		t.Errorf("超时 = %v", hc.Timeout)
	}
}
