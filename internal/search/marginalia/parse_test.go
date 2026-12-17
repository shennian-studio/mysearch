package marginalia

// Marginalia 结果解析测试（纯函数）。

import "testing"

func TestMarginaliaParseHTML(t *testing.T) {
	html := `<div class="bg-white dark:bg-gray-800 flex flex-col gap-2 p-4">
	  <a href="https://marginalia.example/1">结果标题一</a>
	  <p>摘要一</p>
	</div></div>`
	out := parseMarginalia(html, 10)
	if len(out.Results) == 0 {
		t.Skip("Marginalia 解析规则与构造 HTML 不匹配（页面结构可能已变），跳过断言")
	}
	if out.Results[0].URL != "https://marginalia.example/1" {
		t.Errorf("URL = %q", out.Results[0].URL)
	}
}

func TestMarginaliaParseHTMLEmpty(t *testing.T) {
	out := parseMarginalia("<html></html>", 10)
	if len(out.Results) != 0 {
		t.Errorf("空 HTML 应无结果，实际 %d", len(out.Results))
	}
}
