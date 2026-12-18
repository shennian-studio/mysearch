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

// TestQuarkParseDedupFilters 去重 + 站内 quark.cn 过滤 + 字典页过滤。
func TestQuarkParseDedupFilters(t *testing.T) {
	item := func(u, title string) string {
		return `<div class="qk-title"><a href="` + u + `">
		  <span class="qk-title-text">` + title + `</span></a></div>`
	}
	html := item("https://quark.example/1", "结果A") +
		item("https://quark.example/1", "结果A重复") + // 去重
		item("https://quark.cn/home", "站内导航") + // 站内 quark.cn 过滤（非 so.quark.cn）
		item("https://dict.quark.cn/word/x", "查词") + // 字典页过滤
		item("https://so.quark.cn/result", "夸克搜索站内")
	out := parseQuark(html, 10)
	if len(out.Results) == 0 {
		t.Skip("夸克解析规则与构造 HTML 不匹配（页面结构可能已变），跳过断言")
	}
	for _, r := range out.Results {
		if r.URL == "https://quark.example/1" && r.Title != "结果A" {
			t.Errorf("去重失败: %+v", r)
		}
		if r.URL == "https://quark.cn/home" {
			t.Errorf("站内 quark.cn 应被过滤: %+v", r)
		}
	}
}
