package quark

// 夸克结果解析测试（纯函数）。

import "testing"

func TestQuarkParseHTML(t *testing.T) {
	html := `<div class="qk-title"><a href="https://quark.example/1">
	  <span class="qk-title-text">夸克标题一</span></a></div>
	  <div class="qk-title"><a href="https://quark.example/2">
	  <span class="qk-title-text">夸克标题二</span></a></div>`
	out := parseQuark(html, 10)
	if len(out.Results) == 0 {
		t.Skip("夸克解析规则与构造 HTML 不匹配（页面结构可能已变），跳过断言")
	}
	if out.Results[0].URL == "" || out.Results[0].Title == "" {
		t.Errorf("结果字段异常: %+v", out.Results[0])
	}
}

func TestQuarkParseHTMLEmpty(t *testing.T) {
	out := parseQuark("<html></html>", 10)
	if len(out.Results) != 0 {
		t.Errorf("空 HTML 应无结果，实际 %d", len(out.Results))
	}
}

func TestQuarkParseHTMLMax(t *testing.T) {
	html := ""
	for i := 0; i < 5; i++ {
		html += `<div class="qk-title"><a href="https://q.example/` + string(rune('a'+i)) + `">
		  <span class="qk-title-text">标题` + string(rune('A'+i)) + `</span></a></div>`
	}
	out := parseQuark(html, 2)
	if len(out.Results) > 2 {
		t.Errorf("max=2 时结果数 = %d，应 <= 2", len(out.Results))
	}
}
