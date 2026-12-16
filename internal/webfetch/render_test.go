package webfetch

import (
	"strings"
	"testing"

	"mysearch/internal/moli"
)

func TestFromMetaStructured(t *testing.T) {
	html := `<html><head><title>页面标题</title></head><body>
<h1>大标题</h1><p>正文内容</p>
</body></html>`
	meta := moli.FetchMeta{
		FinalURL: "https://example.com/final",
		Status:   200,
		Title:    "页面标题",
		HTML:     html,
	}
	r := FromMeta("https://example.com/req", meta)

	if r.URL != "https://example.com/req" {
		t.Errorf("url = %q", r.URL)
	}
	if r.FinalURL != "https://example.com/final" {
		t.Errorf("final_url = %q", r.FinalURL)
	}
	if r.StatusCode != 200 {
		t.Errorf("status_code = %d", r.StatusCode)
	}
	if r.Title != "页面标题" {
		t.Errorf("title = %q", r.Title)
	}
	if r.Kind != "markdown" {
		t.Errorf("kind = %q", r.Kind)
	}
	if r.Truncated {
		t.Error("truncated 应为 false")
	}
	if !strings.Contains(r.Text, "# 大标题") {
		t.Errorf("text 应含 markdown 标题:\n%s", r.Text)
	}
	if r.HTMLLen != len(html) {
		t.Errorf("html_len = %d", r.HTMLLen)
	}
}

func TestFromMetaFallbackTitle(t *testing.T) {
	// moli 没给 title 时，从 <title> 兜底
	meta := moli.FetchMeta{FinalURL: "u", Status: 200, HTML: `<html><head><title>兜底标题</title></head><body>x</body></html>`}
	r := FromMeta("u", meta)
	if r.Title != "兜底标题" {
		t.Errorf("title = %q", r.Title)
	}
}

func TestRenderHasTrustNoticeAndHeader(t *testing.T) {
	r := Result{
		URL:        "https://example.com/a",
		FinalURL:   "https://example.com/a",
		StatusCode: 200,
		Title:      "T",
		Kind:       "markdown",
		Text:       "# Body\n\nhello",
	}
	out := r.Render()
	if !strings.HasPrefix(out, "Fetched https://example.com/a (HTTP 200)") {
		t.Errorf("缺 Fetched 头:\n%s", out)
	}
	if !strings.Contains(out, TrustNotice) {
		t.Errorf("缺信任提示:\n%s", out)
	}
	if !strings.Contains(out, "# Body") {
		t.Errorf("缺正文:\n%s", out)
	}
	if strings.Contains(out, TruncationFooter) {
		t.Errorf("未截断时不该有脚注:\n%s", out)
	}
}

func TestRenderTruncationFooter(t *testing.T) {
	r := Result{
		URL:        "https://example.com/a",
		StatusCode: 200,
		Kind:       "markdown",
		Text:       strings.Repeat("x", MaxOutputChars*2),
		Truncated:  true,
	}
	out := r.Render()
	if !strings.Contains(out, TruncationFooter) {
		t.Errorf("截断时应带脚注")
	}
	if len(out) > MaxOutputChars+len(TruncationFooter)+64 {
		t.Errorf("输出超上限: %d", len(out))
	}
}

func TestRenderCapsLongBody(t *testing.T) {
	// 即使没标 truncated，超长正文也要截断并加脚注
	r := Result{
		URL:        "https://example.com/a",
		StatusCode: 200,
		Kind:       "markdown",
		Text:       strings.Repeat("y", MaxOutputChars*3),
	}
	out := r.Render()
	if !strings.Contains(out, TruncationFooter) {
		t.Errorf("超长正文应带截断脚注")
	}
	if len(out) > MaxOutputChars+64 {
		t.Errorf("输出超上限: %d", len(out))
	}
}

// 主内容提取接入：文章页应去导航/广告；纯导航页应回退全文（不退化）。
func TestFromMetaMainContentExtract(t *testing.T) {
	article := `<html><head><title>文章标题</title></head><body>
<nav><a href="/a">频道A</a><a href="/b">频道B</a><a href="/c">频道C</a></nav>
<main><article><h1>正文大标题</h1><p>这是正文第一段。</p><p>这是正文第二段。</p></article></main>
</body></html>`
	meta := moli.FetchMeta{FinalURL: "https://e.com/p", Status: 200, Title: "文章标题", HTML: article}
	r := FromMeta("https://e.com/req", meta)
	if !strings.Contains(r.Text, "正文大标题") {
		t.Errorf("正文未保留: %q", r.Text)
	}
	// 主内容提取应去掉导航链接（回退全文才可能保留）
	if strings.Contains(r.Text, "频道A") {
		t.Errorf("导航未去除（主内容提取失败?）: %q", r.Text)
	}
}

func TestFromMetaNavOnlyFallsBack(t *testing.T) {
	nav := `<html><head><title>导航站</title></head><body>
<nav><a href="/a">频道A</a><a href="/b">频道B</a><a href="/c">频道C</a><a href="/d">频道D</a></nav>
</body></html>`
	meta := moli.FetchMeta{FinalURL: "https://e.com/", Status: 200, Title: "导航站", HTML: nav}
	r := FromMeta("https://e.com/req", meta)
	// 纯导航页：主内容提取判不可读 → 回退全文；全文提取也会跳过 nav →
	// 正文为空是合理的（本就无正文）。只验证不 panic + 元数据保留。
	if r.Title != "导航站" {
		t.Errorf("标题应保留: %q", r.Title)
	}
	if r.URL != "https://e.com/req" || r.StatusCode != 200 {
		t.Errorf("元数据错: %+v", r)
	}
}
