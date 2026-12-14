package fetch

import (
	"strings"
	"testing"
)

func TestExtractMarkdownBasics(t *testing.T) {
	html := `<html><head><title>T</title><style>.x{}</style></head><body>
<nav>Navigation junk</nav>
<h1>Main Title</h1>
<p>Hello <strong>world</strong> and <em>others</em>.</p>
<ul><li>one</li><li>two</li></ul>
<ol><li>first</li><li>second</li></ol>
<pre><code class="language-go">func main() {
    println("hi")
}</code></pre>
<p>See <a href="https://example.com/x">this link</a>.</p>
<blockquote>quoted text</blockquote>
<hr>
<footer>Footer junk</footer>
</body></html>`
	md := ExtractMarkdown(html)

	must := []string{
		"# Main Title",
		"**world**",
		"*others*",
		"- one",
		"1. first",
		"```go",
		"func main() {",
		"[this link](https://example.com/x)",
		"> quoted text",
		"---",
	}
	for _, m := range must {
		if !strings.Contains(md, m) {
			t.Errorf("输出缺少 %q\n实际:\n%s", m, md)
		}
	}
	for _, bad := range []string{"Navigation junk", "Footer junk", ".x{}"} {
		if strings.Contains(md, bad) {
			t.Errorf("输出不该包含 %q\n实际:\n%s", bad, md)
		}
	}
}

func TestExtractMarkdownTable(t *testing.T) {
	html := `<table>
<thead><tr><th>Name</th><th>Count</th></tr></thead>
<tbody><tr><td>alpha</td><td>1</td></tr><tr><td>beta</td><td>2</td></tr></tbody>
</table>`
	md := ExtractMarkdown(html)
	for _, m := range []string{"| Name | Count |", "| --- | --- |", "| alpha | 1 |", "| beta | 2 |"} {
		if !strings.Contains(md, m) {
			t.Errorf("表格输出缺少 %q\n实际:\n%s", m, md)
		}
	}
}

func TestExtractMarkdownNestedList(t *testing.T) {
	html := `<ul><li>a<ul><li>a1</li></ul></li><li>b</li></ul>`
	md := ExtractMarkdown(html)
	if !strings.Contains(md, "- a") {
		t.Errorf("缺顶层列表项:\n%s", md)
	}
	if !strings.Contains(md, "  - a1") {
		t.Errorf("缺嵌套列表缩进:\n%s", md)
	}
}

func TestExtractMarkdownEmpty(t *testing.T) {
	if got := ExtractMarkdown(""); got != "" {
		t.Errorf("空输入应返回空串，得到 %q", got)
	}
	if got := ExtractMarkdown("<html><body></body></html>"); got != "" {
		t.Errorf("空正文应返回空串，得到 %q", got)
	}
}

func TestExtractMarkdownNoExcessiveBlankLines(t *testing.T) {
	html := strings.Repeat("<p>para</p>", 20)
	md := ExtractMarkdown(html)
	if strings.Contains(md, "\n\n\n") {
		t.Errorf("不应出现连续三个换行:\n%q", md)
	}
}
