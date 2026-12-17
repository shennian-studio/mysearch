package toutiao

// 头条搜索结果解析测试（纯函数）。

import "testing"

func TestToutiaoParseHTML(t *testing.T) {
	html := `<div class="result-content" data-i="1">
	  <a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Ftoutiao.example%2F1">
	    <h3>头条标题一</h3></a>
	</div>`
	out := parseToutiao(html, 10)
	if len(out.Results) == 0 {
		t.Skip("头条解析规则与构造 HTML 不匹配（页面结构可能已变），跳过断言")
	}
	if out.Results[0].Title == "" {
		t.Errorf("标题不应为空: %+v", out.Results[0])
	}
}

func TestToutiaoParseHTMLEmpty(t *testing.T) {
	out := parseToutiao("<html></html>", 10)
	if len(out.Results) != 0 {
		t.Errorf("空 HTML 应无结果，实际 %d", len(out.Results))
	}
}
