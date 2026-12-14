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
