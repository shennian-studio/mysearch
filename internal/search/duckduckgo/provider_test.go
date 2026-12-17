package duckduckgo

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseHTMLResults(t *testing.T) {
	html := `<a class="result__a" href="https://golang.org/doc">Go 文档</a>
	  <a class="result__snippet" href="#">编程语言文档</a>
	  <a class="result__a" href="https://go.dev/blog">Go 博客</a>
	  <a class="result__a" href="">空URL</a>
	  <a class="result__a" href="https://x.com"></a>`
	out := parseHTMLResults(html, 10)
	if len(out.Results) != 2 {
		t.Fatalf("应解析 2 条（空 u/t 被滤），实际 %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].URL != "https://golang.org/doc" || out.Results[0].Title != "Go 文档" {
		t.Errorf("第一条错: %+v", out.Results[0])
	}
	if out.Results[0].Snippet != "编程语言文档" {
		t.Errorf("摘要未提取: %q", out.Results[0].Snippet)
	}
	if out.Results[0].Engine != "duckduckgo" {
		t.Errorf("engine 错: %q", out.Results[0].Engine)
	}
	if out.Results[1].URL != "https://go.dev/blog" {
		t.Errorf("第二条 URL 错: %q", out.Results[1].URL)
	}
}

func TestParseHTMLResultsMaxAndEmpty(t *testing.T) {
	html := `<a class="result__a" href="https://a.com">A</a>
	  <a class="result__a" href="https://b.com">B</a>
	  <a class="result__a" href="https://c.com">C</a>`
	if out := parseHTMLResults("", 10); len(out.Results) != 0 {
		t.Errorf("空应 0")
	}
	if out := parseHTMLResults(html, 2); len(out.Results) != 2 {
		t.Errorf("max=2 应 2，实际 %d", len(out.Results))
	}
}

func TestDecodeRedirect(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://duckduckgo.com/l/?uddg=https%3A%2F%2Fgolang.org%2Fdoc&rut=x", "https://golang.org/doc"},
		{"//duckduckgo.com/l/?uddg=https%3A%2F%2Fgo.dev%2Fblog&rut=y", "https://go.dev/blog"},
		{"https://example.com/direct&amp;a=1", "https://example.com/direct&a=1"},
		{"//cdn.example.com/x", "https://cdn.example.com/x"},
	}
	for _, c := range cases {
		if got := decodeRedirect(c.in); got != c.want {
			t.Errorf("decodeRedirect(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDDGJoinCookies(t *testing.T) {
	cs := []*http.Cookie{
		{Name: "a", Value: "1"},
		{Name: "b", Value: "2"},
	}
	if got := joinCookies(cs); got != "a=1; b=2" {
		t.Errorf("joinCookies = %q", got)
	}
	if got := joinCookies(nil); got != "" {
		t.Errorf("nil 应返回空，实际 %q", got)
	}
}

func TestDDGReadLimited(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0123456789"))
	}))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := readLimited(resp, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 5 {
		t.Errorf("读取长度 = %d, want 5", len(b))
	}
}

func TestDDGProviderContract(t *testing.T) {
	p := New()
	if p.ID() != "duckduckgo" {
		t.Errorf("ID = %q", p.ID())
	}
	if p.Label() != "DuckDuckGo" {
		t.Errorf("Label = %q", p.Label())
	}
	if !p.NoAuth() {
		t.Error("DuckDuckGo 应为 NoAuth")
	}
}
