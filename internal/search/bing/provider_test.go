package bing

// Bing provider 测试：HTML 解析 + HTTP 通道（httptest 假服务器，不打真实网络）。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/search"
)

const bingHTML = `<html><body>
<ul>
<li class="b_algo">
  <h2><a href="https://golang.org/doc">Go 官方文档</a></h2>
  <p>Go 编程语言文档与教程。</p>
</li>
<li class="b_algo">
  <div class="b_algoheader"><a href="https://go.dev/blog">Go 博客</a></div>
  <h2>Go 博客</h2>
  <p>发布公告。</p>
</li>
<li class="b_algo">
  <h2><a href="#">锚点链接</a></h2>
  <p>应被跳过。</p>
</li>
<li class="b_algo">
  <h2><a href="https://example.com/3">第三条</a></h2>
  <p>摘要三。</p>
</li>
</ul>
</body></html>`

func TestParseBing(t *testing.T) {
	out := parseBing(bingHTML, 10)
	if len(out.Results) != 3 {
		t.Fatalf("应解析 3 条（锚点链接跳过），实际 %d: %+v", len(out.Results), out.Results)
	}
	r := out.Results[0]
	if r.URL != "https://golang.org/doc" {
		t.Errorf("URL = %q", r.URL)
	}
	if r.Title != "Go 官方文档" {
		t.Errorf("Title = %q", r.Title)
	}
	if r.Snippet != "Go 编程语言文档与教程。" {
		t.Errorf("Snippet = %q", r.Snippet)
	}
	// 新版结构（b_algoheader 里的链接）也要能取到
	if out.Results[1].URL != "https://go.dev/blog" {
		t.Errorf("新版结构 URL = %q", out.Results[1].URL)
	}
}

func TestParseBingMaxLimit(t *testing.T) {
	out := parseBing(bingHTML, 2)
	if len(out.Results) != 2 {
		t.Errorf("max=2 应返回 2 条，实际 %d", len(out.Results))
	}
}

func TestParseBingEmptyHTML(t *testing.T) {
	out := parseBing("<html><body></body></html>", 10)
	if len(out.Results) != 0 {
		t.Errorf("空 HTML 应无结果，实际 %d", len(out.Results))
	}
}

func TestSearchViaHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("q"); got != "golang" {
			t.Errorf("查询参数 = %q, want golang", got)
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(bingHTML))
	}))
	defer srv.Close()

	p := New()
	ctx := search.Ctx{
		Ctx:       context.Background(),
		TimeoutMs: 5000,
		Extra:     map[string]string{"search_base": srv.URL},
	}
	out, err := p.Search("golang", 5, ctx)
	if err != nil {
		t.Fatalf("搜索失败: %v", err)
	}
	if len(out.Results) == 0 {
		t.Fatal("应解析出结果")
	}
}

func TestSearchUnreachable(t *testing.T) {
	p := New()
	ctx := search.Ctx{
		Ctx:       context.Background(),
		TimeoutMs: 500,
		Extra:     map[string]string{"search_base": "http://127.0.0.1:1"},
	}
	if _, err := p.Search("q", 5, ctx); err == nil {
		t.Error("服务不可达应返回错误")
	}
}

func TestProviderContract(t *testing.T) {
	p := New()
	if p.ID() != "bing" {
		t.Errorf("ID = %q", p.ID())
	}
	if p.Label() != "Bing" {
		t.Errorf("Label = %q", p.Label())
	}
	if !p.NoAuth() {
		t.Error("Bing 应为 NoAuth")
	}
}
