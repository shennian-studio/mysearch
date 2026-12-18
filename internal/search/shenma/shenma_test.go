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

// TestJSONField 各种字段提取边缘。
func TestJSONField(t *testing.T) {
	cases := []struct{ s, key, want string }{
		{`{"a":"1","b":"2"}`, "a", "1"},
		{`{"a":"1","b":"2"}`, "b", "2"},
		{`{"a":"1","b":"2"}`, "c", ""},          // key 不存在
		{`{"a":"含\"转义\"引号"}`, "a", `含\"转义\"引号`}, // 转义引号不算结束
		{`{"a":"未闭合`, "a", ""},                  // 结束引号缺失
		{``, "a", ""},                           // 空串
		{`{"a":1}`, "a", ""},                    // 非字符串值（无引号）
	}
	for _, c := range cases {
		if got := jsonField(c.s, c.key); got != c.want {
			t.Errorf("jsonField(%q,%q) = %q, want %q", c.s, c.key, got, c.want)
		}
	}
}

// TestParseShenmaFilters 推广/广告/赞助过滤 + 去重 + title 空跳过。
func TestParseShenmaFilters(t *testing.T) {
	reco := func(s string) string {
		return `<div class="sc" data-reco="` + html.EscapeString(s) + `"></div>`
	}
	fixture := `<html><body>` +
		reco(`{"article_title":"正常结果","norm_url":"https://a.com/1"}`) +
		reco(`{"article_title":"某推广内容","norm_url":"https://ad.com/1"}`) + // 推广过滤
		reco(`{"article_title":"正常结果","norm_url":"https://a.com/1"}`) + // 去重
		reco(`{"article_title":"","norm_url":"https://b.com/2"}`) + // title 空跳过
		reco(`{"article_title":"xxx广告","norm_url":"https://c.com/3"}`) + // 广告过滤
		reco(`{"article_title":"正常2","norm_url":"https://d.com/4"}`) +
		`</body></html>`
	out := parseShenma(fixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("过滤/去重后应 2 条, got %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].URL != "https://a.com/1" || out.Results[1].URL != "https://d.com/4" {
		t.Errorf("URL 顺序异常: %+v", out.Results)
	}
}

// TestParseShenmaMax max 截断。
func TestParseShenmaMax(t *testing.T) {
	reco := func(s string) string {
		return `<div class="sc" data-reco="` + html.EscapeString(s) + `"></div>`
	}
	fixture := `<html><body>` +
		reco(`{"article_title":"A","norm_url":"https://a.com/1"}`) +
		reco(`{"article_title":"B","norm_url":"https://a.com/2"}`) +
		reco(`{"article_title":"C","norm_url":"https://a.com/3"}`) +
		`</body></html>`
	out := parseShenma(fixture, 2)
	if len(out.Results) != 2 {
		t.Errorf("max=2 应 2 条, got %d", len(out.Results))
	}
}
