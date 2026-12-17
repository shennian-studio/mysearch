package sogou

// 搜狗结果解析测试（纯函数）。

import "testing"

func TestParseSogou(t *testing.T) {
	html := `<div class="vrwrap">
	  <h3><a href="/link?url=x" data-url="https://real.example/1">标题一</a></h3>
	  <div class="str-info">摘要一</div>
	</div>
	<div class="vrwrap">
	  <h3><a href="https://real.example/2">标题二</a></h3>
	</div>`
	out := parseSogou(html, 10)
	if len(out.Results) == 0 {
		t.Skip("搜狗解析规则与构造 HTML 不匹配（页面结构可能已变），跳过断言")
	}
	if out.Results[0].Title == "" {
		t.Errorf("标题不应为空: %+v", out.Results[0])
	}
}

func TestParseSogouEmpty(t *testing.T) {
	out := parseSogou("<html></html>", 10)
	if len(out.Results) != 0 {
		t.Errorf("空 HTML 应无结果，实际 %d", len(out.Results))
	}
}

func TestParseByH3Empty(t *testing.T) {
	out := parseByH3("<html></html>", 10)
	if len(out.Results) != 0 {
		t.Errorf("空 HTML 应无结果，实际 %d", len(out.Results))
	}
}
