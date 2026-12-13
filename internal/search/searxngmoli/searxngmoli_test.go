package searxngmoli

import (
	"testing"

	"mysearch/internal/moli"
)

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

func TestDetectChallengeMetaRefresh(t *testing.T) {
	html := `<html><head><meta http-equiv="refresh" content="2; url=/.within.website/x/cmd/anubis/api/pass-challenge?token=abc"></head><body>redirecting</body></html>`
	ci := moli.DetectChallenge(html, "https://searx.oloke.xyz/search?q=go")
	if ci.Kind != "metarefresh" {
		t.Fatalf("kind = %q, want metarefresh", ci.Kind)
	}
	if ci.WaitSec != 2 {
		t.Errorf("waitSec = %d, want 2", ci.WaitSec)
	}
	if ci.Refresh != "https://searx.oloke.xyz/.within.website/x/cmd/anubis/api/pass-challenge?token=abc" {
		t.Errorf("refresh = %q", ci.Refresh)
	}
}

func TestDetectChallengePow(t *testing.T) {
	html := `<html><body><div>Working on the proof...</div><p>Hashes checked: 12</p></body></html>`
	if got := moli.DetectChallenge(html, "https://x/").Kind; got != "pow" {
		t.Errorf("kind = %q, want pow", got)
	}
}

func TestDetectChallengeNone(t *testing.T) {
	html := `<html><body><article class="result"><h3><a href="https://go.dev/">Go</a></h3></article></body></html>`
	if got := moli.DetectChallenge(html, "https://x/").Kind; got != "none" {
		t.Errorf("kind = %q, want none", got)
	}
}

func TestResolveURL(t *testing.T) {
	cases := map[string]string{
		"/abs/path":           "https://host.tld/abs/path",
		"https://other.tld/x": "https://other.tld/x",
		"rel/path":            "https://host.tld/dir/rel/path",
	}
	for in, want := range cases {
		if got := moli.ResolveURL("https://host.tld/dir/page", in); got != want {
			t.Errorf("resolveURL(%q) = %q, want %q", in, got, want)
		}
	}
}
