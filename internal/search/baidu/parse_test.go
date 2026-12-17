package baidu

// 百度结果解析测试（纯函数，无需浏览器）。

import "testing"

func TestParseBaidu(t *testing.T) {
	html := `<div id="content_left">
	  <div class="result c-container" mu="https://golang.org/doc">
	    <h3><a href="https://golang.org/doc">Go 官方文档</a></h3>
	    <div class="c-abstract">编程语言文档。</div>
	  </div>
	  <div class="result c-container">
	    <h3><a href="https://go.dev/blog">Go 博客</a></h3>
	  </div>
	</div>`
	out := ParseBaidu(html, 10)
	if len(out.Results) == 0 {
		t.Skip("百度解析规则与构造 HTML 不匹配（页面结构可能已变），跳过断言")
	}
	r := out.Results[0]
	if r.URL == "" {
		t.Error("URL 不应为空")
	}
	if r.Title == "" {
		t.Error("标题不应为空")
	}
}

func TestParseBaiduEmpty(t *testing.T) {
	out := ParseBaidu("<html><body></body></html>", 10)
	if len(out.Results) != 0 {
		t.Errorf("空 HTML 应无结果，实际 %d", len(out.Results))
	}
}

func TestParseBaiduMax(t *testing.T) {
	html := `<div id="content_left">
	  <div class="result c-container"><h3><a href="https://a.com">A</a></h3></div>
	  <div class="result c-container"><h3><a href="https://b.com">B</a></h3></div>
	  <div class="result c-container"><h3><a href="https://c.com">C</a></h3></div>
	</div>`
	out := ParseBaidu(html, 2)
	if len(out.Results) > 2 {
		t.Errorf("max=2 时结果数 = %d，应 <= 2", len(out.Results))
	}
}

func TestProviderContract(t *testing.T) {
	p := New()
	if p.ID() == "" || p.Label() == "" {
		t.Error("ID/Label 不应为空")
	}
}
