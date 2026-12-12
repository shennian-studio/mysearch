package searxngmoli

import "testing"

const fixture = `<html><body>
<article class="result result-default"><h3><a href="https://go.dev/">The Go Programming Language</a></h3>
<p class="content">Go 是…</p></article>
<article class="result"><h3><a href="https://www.runoob.com/go/">Go 语言教程</a></h3></article>
<article class="result"><h3><a href="/search?q=inner">站内链接</a></h3></article>
</body></html>`

func TestParseSearXNG(t *testing.T) {
	out := parseSearXNG(fixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2 results (站内链接应过滤), got %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].URL != "https://go.dev/" {
		t.Errorf("url: %q", out.Results[0].URL)
	}
	if out.Results[0].Snippet == "" {
		t.Error("snippet should be extracted")
	}
}
