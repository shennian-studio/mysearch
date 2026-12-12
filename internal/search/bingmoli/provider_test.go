package bingmoli

import (
	"strings"
	"testing"
)

const bingFixture = `<html><body>
<li class="b_algo"><h2><a href="https://go.dev/">The Go Programming Language</a></h2>
<div class="b_caption"><p>Go is an open source programming language.</p></div></li>
<li class="b_algo"><h2><a href="https://www.runoob.com/go/go-tutorial.html">Go 语言教程 | 菜鸟教程</a></h2>
<div class="b_caption"><p>面向初学者的教程。</p></div></li>
</body></html>`

func TestParseBing(t *testing.T) {
	out := parseBing(bingFixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2 results, got %d", len(out.Results))
	}
	if out.Results[0].Title != "The Go Programming Language" {
		t.Errorf("title: %q", out.Results[0].Title)
	}
	if out.Results[0].URL != "https://go.dev/" {
		t.Errorf("url: %q", out.Results[0].URL)
	}
	if out.Results[0].Snippet == "" {
		t.Error("snippet should be extracted")
	}
	if out.Provider != "bing-moli" {
		t.Errorf("provider: %q", out.Provider)
	}
}

func TestParseBingMax(t *testing.T) {
	if got := len(parseBing(bingFixture, 1).Results); got != 1 {
		t.Fatalf("max=1 => 1 result, got %d", got)
	}
}

func TestDecodeBingURL(t *testing.T) {
	// Bing 的 u=a1<base64url> 形式应解码回真实 URL
	in := "https://www.bing.com/ck/a?!&&p=1&u=a1aHR0cHM6Ly9nby5kZXYvb"
	got := decodeBingURL(in)
	if !strings.Contains(got, "http") {
		t.Errorf("decoded url should be absolute: %q", got)
	}
}
