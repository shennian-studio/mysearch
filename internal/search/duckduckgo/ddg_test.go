package duckduckgo

import "testing"

const ddgFixture = `
<a class="result__a" href="https://example.com/ddg">DDG 结果标题</a><a class="result__snippet">DDG 摘要文本</a>
<a class="result__a" href="">空URL</a>
<a class="result__a" href="https://example.com/empty"></a>
`

func TestParseHTMLResults(t *testing.T) {
	out := parseHTMLResults(ddgFixture, 10)
	if len(out.Results) != 1 {
		t.Fatalf("期望 1 条（空 u/t 被滤），得 %d: %+v", len(out.Results), out.Results)
	}
	r := out.Results[0]
	if r.Title != "DDG 结果标题" || r.URL != "https://example.com/ddg" {
		t.Errorf("结果错: %+v", r)
	}
	if len(r.Snippet) == 0 {
		t.Errorf("摘要未提取")
	}
	if r.Engine != "duckduckgo" {
		t.Errorf("engine 错: %q", r.Engine)
	}
}

func TestParseHTMLResultsMaxAndEmpty(t *testing.T) {
	if out := parseHTMLResults("", 10); len(out.Results) != 0 {
		t.Errorf("空应 0")
	}
	if out := parseHTMLResults(ddgFixture, 1); len(out.Results) != 1 {
		t.Errorf("max=1 应 1")
	}
}
