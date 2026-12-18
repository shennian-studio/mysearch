package searxngmoli

// Provider getter 与 parseSearXNG 边界补测。

import (
	"testing"
)

func TestProviderMeta(t *testing.T) {
	p := New()
	if p.ID() != "searxng-moli" {
		t.Errorf("ID: %q", p.ID())
	}
	if p.Label() == "" {
		t.Error("Label 非空")
	}
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
}

func TestNewWithEgress(t *testing.T) {
	p := NewWithEgress(`{"mihomo":"http://x:10020"}`)
	if p.egress["mihomo"] != "http://x:10020" {
		t.Errorf("egress mihomo: %+v", p.egress)
	}
	// 非法 JSON → 空 map
	p2 := NewWithEgress(`{bad`)
	if len(p2.egress) != 0 {
		t.Errorf("非法 JSON 应空 map: %+v", p2.egress)
	}
}

func TestParseSearXNGRelativeLink(t *testing.T) {
	// 相对/内链 → 过滤；绝对外链 → 保留
	html := `<article class="result"><h3><a href="/search?q=x">内链</a></h3></article>
<article class="result"><h3><a href="https://ok.com/">正常</a></h3></article>`
	out := parseSearXNG(html, 10)
	if len(out.Results) != 1 || out.Results[0].URL != "https://ok.com/" {
		t.Errorf("内链应过滤: %+v", out.Results)
	}
}
