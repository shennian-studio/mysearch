package quark

import "testing"

const fixture = `<html><body>
<div class="qk-title qk-title-size-xl"><div class="qk-title-content">
  <a target="_blank" href="https://golang.google.cn/" class="qk-link-wrapper">
    <div class="qk-title-text-wrapper"><div class="qk-title-text">The <em>Go</em> Programming Language</div></div>
  </a>
</div></div>
<div class="qk-title"><div class="qk-title-content"><a href="https://cloud.tencent.com/developer/article/1"><div class="qk-title-text">Go 语言实践</div></a></div></div>
<div class="qk-title"><div class="qk-title-content"><a href="https://so.quark.cn/nav">站内导航</a></div></div>
</body></html>`

func TestParseQuark(t *testing.T) {
	out := parseQuark(fixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2 results (站内导航应过滤), got %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].Title != "The Go Programming Language" {
		t.Errorf("title: %q", out.Results[0].Title)
	}
	if out.Results[0].URL != "https://golang.google.cn/" {
		t.Errorf("url: %q", out.Results[0].URL)
	}
}
