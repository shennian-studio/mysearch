package quark

// Provider getter 与 parseQuark 边界补测。

import (
	"testing"
)

func TestProviderMeta(t *testing.T) {
	p := &Provider{}
	if p.ID() != "quark-moli" {
		t.Errorf("ID: %q", p.ID())
	}
	if p.Label() == "" {
		t.Error("Label 非空")
	}
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
}

func TestParseQuarkSkipAd(t *testing.T) {
	// 广告块（含 ad 标记）→ 跳过
	html := `<div class="qk-title"><a href="https://ad.com/"><span class="qk-title-text">广告</span></a></div>
<div class="qk-title"><a href="https://ok.com/"><span class="qk-title-text">正常</span></a></div>`
	out := parseQuark(html, 10)
	if len(out.Results) != 1 || out.Results[0].URL != "https://ok.com/" {
		t.Errorf("广告应跳过: %+v", out.Results)
	}
}

func TestParseQuarkSkipDict(t *testing.T) {
	// 词典页（翻译/字典）→ 跳过
	html := `<div class="qk-title"><a href="https://dict.com/"><span class="qk-title-text">翻译 英语</span></a></div>`
	out := parseQuark(html, 10)
	if len(out.Results) != 0 {
		t.Errorf("词典应跳过: %+v", out.Results)
	}
}

func TestParseQuarkSkipSiteNav(t *testing.T) {
	// 站内导航（quark.cn 且非 so.quark.cn）→ 跳过
	html := `<div class="qk-title"><a href="https://www.quark.cn/home"><span class="qk-title-text">首页</span></a></div>
<div class="qk-title"><a href="https://so.quark.cn/search"><span class="qk-title-text">搜索</span></a></div>
<div class="qk-title"><a href="https://ok.com/"><span class="qk-title-text">正常</span></a></div>`
	out := parseQuark(html, 10)
	if len(out.Results) != 2 {
		t.Errorf("站内导航应跳过一个，得 %d: %+v", len(out.Results), out.Results)
	}
}

func TestParseQuarkDedup(t *testing.T) {
	html := `<div class="qk-title"><a href="https://a.com/"><span class="qk-title-text">A</span></a></div>
<div class="qk-title"><a href="https://a.com/"><span class="qk-title-text">A2</span></a></div>`
	out := parseQuark(html, 10)
	if len(out.Results) != 1 {
		t.Errorf("去重应 1 条，得 %d", len(out.Results))
	}
}
