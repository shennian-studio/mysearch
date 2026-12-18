package sogou

// Provider getter 与 parseByH3 边界补测。

import (
	"testing"
)

func TestProviderMeta(t *testing.T) {
	p := &Provider{}
	if p.ID() != "sogou-moli" {
		t.Errorf("ID: %q", p.ID())
	}
	if p.Label() == "" {
		t.Error("Label 非空")
	}
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
}

func TestParseByH3SkipAd(t *testing.T) {
	// 标题含"推广/广告/赞助" → 跳过
	html := `<h3><a href="https://ad.com/">某推广内容</a></h3>
<h3><a href="https://sponsor.com/">赞助链接</a></h3>
<h3><a href="https://ok.com/">正常结果</a></h3>`
	out := parseByH3(html, 10)
	if len(out.Results) != 1 || out.Results[0].URL != "https://ok.com/" {
		t.Errorf("广告/赞助应跳过: %+v", out.Results)
	}
}

func TestParseByH3SkipEmpty(t *testing.T) {
	// 无 href、空标题、# 开头、/link? 重写
	html := `<h3>no link</h3>
<h3><a href="#">锚点</a></h3>
<h3><a href="/link?url=abc">老版链接</a></h3>`
	out := parseByH3(html, 10)
	if len(out.Results) != 1 {
		t.Fatalf("应 1 条（/link 重写保留），得 %d", len(out.Results))
	}
	if out.Results[0].URL != "https://www.sogou.com/link?url=abc" {
		t.Errorf("/link 应重写: %q", out.Results[0].URL)
	}
}
