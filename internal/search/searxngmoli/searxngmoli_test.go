package searxngmoli

import "testing"

const searxngFixture = `
<article class="result"><h3><a href="https://example.com/a">SearXNG 结果A</a></h3><span class="engine">bing</span>摘要文本</article>
<article class="result"><h3><a href="https://ad.example.com">某推广</a></h3></article>
<article class="result"><h3><a href="/search?q=relative">内链相对</a></h3></article>
<article class="result"><h3><a href="#">锚点</a></h3></article>
`

func TestParseSearXNGFilters(t *testing.T) {
	out := parseSearXNG(searxngFixture, 10)
	if len(out.Results) != 1 {
		t.Fatalf("期望 1 条（广告+内链+锚点被滤），得 %d: %+v", len(out.Results), out.Results)
	}
	r := out.Results[0]
	if r.Title != "SearXNG 结果A" || r.URL != "https://example.com/a" {
		t.Errorf("结果A错: %+v", r)
	}
	if r.Engine != "bing" {
		t.Errorf("engine 未提取: %q", r.Engine)
	}
	if len(out.Results[0].Snippet) == 0 {
		t.Errorf("摘要未提取")
	}
}

func TestParseSearXNGMaxAndEmpty(t *testing.T) {
	if out := parseSearXNG("", 10); len(out.Results) != 0 {
		t.Errorf("空页面应 0")
	}
	out := parseSearXNG(searxngFixture, 1)
	if len(out.Results) != 1 {
		t.Errorf("max=1 应 1")
	}
}
