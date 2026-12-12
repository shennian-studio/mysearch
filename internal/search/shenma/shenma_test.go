package shenma

import (
	"html"
	"testing"
)

func TestParseShenma(t *testing.T) {
	// 神马把标题/URL 放在 data-reco 属性里，属性中的 JSON 引号被转义为 "
	reco1 := html.EscapeString(`{"article_title":"Go 语言教程","norm_url":"https://www.runoob.com/go/go-tutorial.html"}`)
	reco2 := html.EscapeString(`{"article_title":"Go 教程（超详版）","norm_url":"https://www.lvyenet.com/go"}`)
	fixture := `<html><body>
<div class="sc" data-reco="` + reco1 + `">
  <div class="qk-title"><a href="https://www.runoob.com/go/go-tutorial.html">Go 语言教程</a></div>
</div>
<div class="sc" data-reco="` + reco2 + `"></div>
</body></html>`

	out := parseShenma(fixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2 results, got %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].Title != "Go 语言教程" {
		t.Errorf("title: %q", out.Results[0].Title)
	}
	if out.Results[0].URL != "https://www.runoob.com/go/go-tutorial.html" {
		t.Errorf("norm_url: %q", out.Results[0].URL)
	}
}
