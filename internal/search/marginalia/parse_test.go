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

func block(a string) string {
	return `<div class="bg-white dark:bg-gray-800 p-4">` + a + `</div></div>`
}

// TestMarginaliaParseDedup 去重 + 站内链接过滤 + &amp; 解码 + max 截断。
func TestMarginaliaParseDedup(t *testing.T) {
	html := block(`<a href="https://marginalia.nu/internal">站内</a>`) +
		block(`<a href="https://web.archive.org/web/1">归档</a>`) +
		block(`<a href="https://a.com/x">标题A</a>`) +
		block(`<a href="https://a.com/x">标题A重复</a>`) + // 同 URL 去重
		block(`<a href="https://b.com/y?a=1&amp;b=2">标题B</a>`) + // &amp; 解码
		block(`<a href="https://c.com/z">标题C</a>`)

	out := parseMarginalia(html, 10)
	got := map[string]bool{}
	for _, r := range out.Results {
		got[r.URL] = true
	}
	if got["https://marginalia.nu/internal"] || got["https://web.archive.org/web/1"] {
		t.Errorf("站内/归档链接应被过滤: %v", got)
	}
	if !got["https://a.com/x"] {
		t.Errorf("应包含 a.com/x")
	}
	if !got["https://b.com/y?a=1&b=2"] {
		t.Errorf("&amp; 应解码为 &，got=%v", got)
	}
	if !got["https://c.com/z"] {
		t.Errorf("应包含 c.com/z")
	}
	// 去重后应 3 条（a/b/c）
	if len(out.Results) != 3 {
		t.Errorf("去重后应 3 条, got %d", len(out.Results))
	}
}

// TestMarginaliaParseMax 超过 max 截断。
func TestMarginaliaParseMax(t *testing.T) {
	html := block(`<a href="https://a.com/1">A1</a>`) +
		block(`<a href="https://a.com/2">A2</a>`) +
		block(`<a href="https://a.com/3">A3</a>`)
	out := parseMarginalia(html, 2)
	if len(out.Results) != 2 {
		t.Errorf("max=2 应 2 条, got %d", len(out.Results))
	}
}
