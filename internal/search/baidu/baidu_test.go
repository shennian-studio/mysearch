package baidu

import "testing"

const baiduFixture = `<html><body>
<div class="result c-container" mu="https://go.dev/doc/">
  <h3><a href="/link?url=abc">Go 官方文档</a></h3>
  <div class="c-abstract">Go 语言官方文档与教程。</div>
</div>
<div class="result c-container" mu="https://www.runoob.com/go/go-tutorial.html">
  <h3><a href="/link?url=xyz">Go 语言教程 | 菜鸟教程</a></h3>
  <div class="c-abstract">面向初学者的 Go 入门教程。</div>
</div>
<div class="result c-container" mu="https://ads.baidu.com/x">
  <h3><a href="/link?url=q">广告</a></h3>
</div>
</body></html>`

func TestParseBaidu(t *testing.T) {
	out := ParseBaidu(baiduFixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2 results (广告应被过滤), got %d", len(out.Results))
	}
	if out.Results[0].URL != "https://go.dev/doc/" {
		t.Errorf("url from mu attr: got %q", out.Results[0].URL)
	}
	if out.Results[0].Title != "Go 官方文档" {
		t.Errorf("title: got %q", out.Results[0].Title)
	}
	if out.Results[0].Snippet == "" {
		t.Error("snippet should not be empty")
	}
	if out.Results[1].URL != "https://www.runoob.com/go/go-tutorial.html" {
		t.Errorf("2nd url: got %q", out.Results[1].URL)
	}
}

func TestParseBaiduMax(t *testing.T) {
	out := ParseBaidu(baiduFixture, 1)
	if len(out.Results) != 1 {
		t.Fatalf("max=1 should return 1 result, got %d", len(out.Results))
	}
}

func TestParseBaiduEmpty(t *testing.T) {
	out := ParseBaidu("<html><body>no results</body></html>", 5)
	if len(out.Results) != 0 {
		t.Fatalf("want 0 results, got %d", len(out.Results))
	}
}
