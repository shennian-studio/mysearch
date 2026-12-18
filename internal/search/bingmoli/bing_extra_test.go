package bingmoli

// Provider getter 与 parseBing 边界补测。

import (
	"strings"
	"testing"
)

func TestProviderMeta(t *testing.T) {
	p := &Provider{}
	if p.ID() != "bing-moli" {
		t.Errorf("ID: %q", p.ID())
	}
	if p.Label() == "" {
		t.Error("Label 非空")
	}
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
}

func TestParseBingAdBlock(t *testing.T) {
	// 推广块（b_ad）应被跳过
	html := `<li class="b_algo b_ad"><h2><a href="https://ad.com/">广告</a></h2></li>
<li class="b_algo"><h2><a href="https://ok.com/">正常</a></h2></li>`
	out := parseBing(html, 10)
	if len(out.Results) != 1 {
		t.Fatalf("广告应跳过，得 %d 条", len(out.Results))
	}
	if out.Results[0].URL != "https://ok.com/" {
		t.Errorf("应保留正常项: %+v", out.Results[0])
	}
}

func TestParseBingSkipDict(t *testing.T) {
	// 词典页（翻译/字典关键词）应跳过
	html := `<li class="b_algo"><h2><a href="https://dict.com/">翻译 英语</a></h2></li>`
	out := parseBing(html, 10)
	if len(out.Results) != 0 {
		t.Errorf("词典页应跳过，得 %d", len(out.Results))
	}
}

func TestParseBingSkipEmpty(t *testing.T) {
	// 无 h2、空 url、# 开头 → 跳过
	html := `<li class="b_algo"><p>no h2</p></li>
<li class="b_algo"><h2><a href="#">anchor</a></h2></li>`
	out := parseBing(html, 10)
	if len(out.Results) != 0 {
		t.Errorf("空/锚点应跳过，得 %d", len(out.Results))
	}
}

func TestDecodeURLBase64(t *testing.T) {
	// "go.dev" base64 = Z28uZGV2
	got, err := decodeURLBase64("Z28uZGV2")
	if err != nil || got != "go.dev" {
		t.Errorf("decode: %q %v", got, err)
	}
	// 坏 base64 → 报错
	if _, err := decodeURLBase64("!!!"); err == nil {
		t.Error("坏 base64 应报错")
	}
}

func TestDecodeBingURLAmp(t *testing.T) {
	got := decodeBingURL("https://a.com/?x=1&amp;y=2")
	if strings.Contains(got, "&amp;") {
		t.Errorf("应替换 &amp;: %q", got)
	}
}

func TestParseBingMaxZero(t *testing.T) {
	// max=0：append 后 len>=0 立即 break，只保留第一条（现状语义）
	out := parseBing(bingFixture, 0)
	if len(out.Results) != 1 {
		t.Errorf("max=0 应 1 条（首条后 break），得 %d", len(out.Results))
	}
}
