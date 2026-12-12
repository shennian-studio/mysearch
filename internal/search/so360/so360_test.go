package so360

import "testing"

const fixture = `<html><body>
<li class="res-list"><h3><a href="https://www.so.com/link?m=abc">Go语言介绍_go language-CSDN博客</a></h3>
<div class="res-desc">摘要内容</div></li>
<li class="res-list"><h3><a href="http://golang.org/">The Go Programming Language</a></h3></li>
<li class="not-res"><h3><a href="https://x/">无关块</a></h3></li>
</body></html>`

func TestParse360(t *testing.T) {
	out := parse360(fixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2 results, got %d", len(out.Results))
	}
	if out.Results[0].Title != "Go语言介绍_go language-CSDN博客" {
		t.Errorf("title: %q", out.Results[0].Title)
	}
	if out.Results[0].Snippet == "" {
		t.Error("snippet should be extracted")
	}
	if out.Provider != "so360-moli" {
		t.Errorf("provider: %q", out.Provider)
	}
}

func TestParse360Max(t *testing.T) {
	if got := len(parse360(fixture, 1).Results); got != 1 {
		t.Fatalf("max=1 => 1 result, got %d", got)
	}
}
