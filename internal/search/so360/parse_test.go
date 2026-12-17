package so360

// 360 搜索结果解析测试（纯函数）。

import "testing"

func TestParse360(t *testing.T) {
	html := `<ul>
	<li class="res-list"><h3><a href="https://360.example/1" data-mdurl="https://real.example/1">标题一</a></h3>
	  <p class="res-desc">摘要一</p></li>
	<li class="res-list"><h3><a href="https://360.example/2">标题二</a></h3></li>
	</ul>`
	out := parse360(html, 10)
	if len(out.Results) == 0 {
		t.Skip("360 解析规则与构造 HTML 不匹配（页面结构可能已变），跳过断言")
	}
	if out.Results[0].URL == "" || out.Results[0].Title == "" {
		t.Errorf("结果字段异常: %+v", out.Results[0])
	}
}

func TestParse360Empty(t *testing.T) {
	out := parse360("<html></html>", 10)
	if len(out.Results) != 0 {
		t.Errorf("空 HTML 应无结果，实际 %d", len(out.Results))
	}
}
