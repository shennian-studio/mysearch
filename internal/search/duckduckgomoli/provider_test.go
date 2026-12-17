package duckduckgomoli

import (
	"testing"
)

const ddgFixture = `<html><body>
<a class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fgolang.org%2Fdoc&rut=x">Go 文档</a>
<a class="result__snippet" href="#">编程语言文档</a>
<a class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fgo.dev%2Fblog&rut=y">Go 博客</a>
<a class="result__a" href="">空URL</a>
<a class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fx.com&rut=z"></a>
</body></html>`

func TestParseDDG(t *testing.T) {
	out := parseDDG(ddgFixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2 results (空 u/t 被滤), got %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].Title != "Go 文档" {
		t.Errorf("title: %q", out.Results[0].Title)
	}
	if out.Results[0].URL != "https://golang.org/doc" {
		t.Errorf("url (应解 uddg): %q", out.Results[0].URL)
	}
	if out.Results[0].Snippet != "编程语言文档" {
		t.Errorf("snippet: %q", out.Results[0].Snippet)
	}
	if out.Provider != "duckduckgo-moli" {
		t.Errorf("provider: %q", out.Provider)
	}
	if out.Results[1].URL != "https://go.dev/blog" {
		t.Errorf("second url: %q", out.Results[1].URL)
	}
}

func TestParseDDGMax(t *testing.T) {
	if got := len(parseDDG(ddgFixture, 1).Results); got != 1 {
		t.Fatalf("max=1 => 1 result, got %d", got)
	}
}

func TestDecodeRedirect(t *testing.T) {
	cases := []struct{ in, want string }{
		{"//duckduckgo.com/l/?uddg=https%3A%2F%2Fgo.dev%2Fblog&rut=y", "https://go.dev/blog"},
		{"https://duckduckgo.com/l/?uddg=https%3A%2F%2Fgolang.org%2Fdoc&rut=x", "https://golang.org/doc"},
		{"https://example.com/direct&amp;a=1", "https://example.com/direct&a=1"},
	}
	for _, c := range cases {
		if got := decodeRedirect(c.in); got != c.want {
			t.Errorf("decodeRedirect(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestProviderContract(t *testing.T) {
	p := New()
	if p.ID() != "duckduckgo-moli" {
		t.Errorf("ID = %q", p.ID())
	}
	if p.Label() != "DuckDuckGo (Moli)" {
		t.Errorf("Label = %q", p.Label())
	}
	if !p.NoAuth() {
		t.Error("should be NoAuth")
	}
}
