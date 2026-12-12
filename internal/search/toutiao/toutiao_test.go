package toutiao

import (
	"strings"
	"testing"
)

const fixture = `<html><body>
<div class="result-content" data-i="0"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fwww.toutiao.com%2Ftrending%2F1">热搜条目</a></div>
<div class="result-content" data-i="1"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fwww.itheima.com%2Fgo">黑马程序员 Go 培训</a></div>
<div class="result-content" data-i="2"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fgo.dev%2F">The Go Programming Language</a></div>
</body></html>`

func TestParseToutiao(t *testing.T) {
	out := parseToutiao(fixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2 results (热搜块应跳过), got %d: %+v", len(out.Results), out.Results)
	}
	if !strings.Contains(out.Results[0].Title, "黑马程序员") {
		t.Errorf("first title: %q", out.Results[0].Title)
	}
	if out.Results[0].URL != "https://www.itheima.com/go" {
		t.Errorf("jump url should be decoded, got %q", out.Results[0].URL)
	}
	if out.Results[1].URL != "https://go.dev/" {
		t.Errorf("2nd url: %q", out.Results[1].URL)
	}
}
