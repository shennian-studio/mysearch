package webfetch

import (
	"strings"
	"testing"

	"mysearch/internal/moli"
)

func TestExtractHTML(t *testing.T) {
	html := `<html><head><title>  标题  </title></head><body>
<nav>导航</nav><h1>大标题</h1>
<p>这是正文第一段，</p>
<script>var x=1;</script>
<div><p>第二段。</p></div>
</body></html>`

	r := ExtractHTML(html, "https://example.com/a")
	if r.Title != "标题" {
		t.Errorf("title = %q", r.Title)
	}
	if !strings.Contains(r.Text, "大标题") || !strings.Contains(r.Text, "正文第一段") || !strings.Contains(r.Text, "第二段") {
		t.Errorf("text 缺正文:\n%s", r.Text)
	}
	if strings.Contains(r.Text, "导航") || strings.Contains(r.Text, "var x") {
		t.Errorf("text 不该含非正文:\n%s", r.Text)
	}
	if r.HTMLLen != len(html) {
		t.Errorf("html_len = %d", r.HTMLLen)
	}
	if r.TextLen != len([]rune(r.Text)) {
		t.Errorf("text_len mismatch")
	}
}

func TestExtractEmptyURL(t *testing.T) {
	if _, err := Extract("moli", "  ", moli.Opts{}); err == nil {
		t.Error("空 URL 应报错")
	}
}
