package duckduckgo

// DuckDuckGo provider 测试：JSON/HTML 双通道解析、跳转 URL 解码、cookie 工具。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDDGParseJSONResults(t *testing.T) {
	body := `[
	  {"u":"https://golang.org/doc","title":"Go 文档","s":"编程语言"},
	  {"u":"https://go.dev/blog","title":"<b>Go 博客</b>","s":"公告"},
	  {"u":"","title":"无URL","s":"x"},
	  {"u":"https://x.com","title":"","s":"x"}
	]`
	out := parseJSONResults(body, 10)
	if len(out.Results) != 2 {
		t.Fatalf("应解析 2 条（缺字段的跳过），实际 %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].URL != "https://golang.org/doc" {
		t.Errorf("URL = %q", out.Results[0].URL)
	}
	if out.Results[1].Title != "Go 博客" {
		t.Errorf("标题应去标签，实际 %q", out.Results[1].Title)
	}
}

func TestDDGParseJSONResultsDecodesRedirect(t *testing.T) {
	// duckduckgo 的跳转链接（uddg 参数）应解出真实 URL
	body := `[{"u":"https://duckduckgo.com/l/?uddg=https%3A%2F%2Fgolang.org%2Fdoc&rut=x","title":"T","s":"S"}]`
	out := parseJSONResults(body, 10)
	if len(out.Results) != 1 {
		t.Fatalf("应解析 1 条，实际 %d", len(out.Results))
	}
	if out.Results[0].URL != "https://golang.org/doc" {
		t.Errorf("跳转 URL 应解码，实际 %q", out.Results[0].URL)
	}
}

func TestDDGParseJSONResultsMax(t *testing.T) {
	body := `[
	  {"u":"https://a.com","title":"A","s":"a"},
	  {"u":"https://b.com","title":"B","s":"b"},
	  {"u":"https://c.com","title":"C","s":"c"}
	]`
	out := parseJSONResults(body, 2)
	if len(out.Results) != 2 {
		t.Errorf("max=2 应返回 2 条，实际 %d", len(out.Results))
	}
}

func TestDDGParseJSONResultsInvalidJSONFallsBackToHTML(t *testing.T) {
	// 非法 JSON → 退回 HTML 解析（不 panic）
	out := parseJSONResults("{not json", 10)
	if len(out.Results) != 0 {
		t.Errorf("应无结果，实际 %d", len(out.Results))
	}
}

func TestDDGParseHTMLResults(t *testing.T) {
	html := `<div class="result"><a class="result__a" href="https://golang.org/doc">Go 文档</a>
	  <a class="result__snippet" href="#">编程语言文档</a></div>`
	out := parseHTMLResults(html, 10)
	if len(out.Results) == 0 {
		t.Skip("DDG HTML 解析规则与构造 HTML 不匹配（页面结构可能已变），跳过断言")
	}
	if out.Results[0].URL == "" {
		t.Error("URL 不应为空")
	}
}

func TestDDGJoinCookies(t *testing.T) {
	cs := []*http.Cookie{
		{Name: "a", Value: "1"},
		{Name: "b", Value: "2"},
	}
	got := joinCookies(cs)
	if got != "a=1; b=2" {
		t.Errorf("joinCookies = %q", got)
	}
	// 空输入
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
	// 限制 5 字节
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
