package toutiao

// Provider getter 与 parseToutiao 边界补测。

import (
	"testing"
)

func TestProviderMeta(t *testing.T) {
	p := &Provider{}
	if p.ID() != "toutiao-moli" {
		t.Errorf("ID: %q", p.ID())
	}
	if p.Label() == "" {
		t.Error("Label 非空")
	}
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
}

func TestParseToutiaoSkipHotBlock(t *testing.T) {
	// 块 0（热搜区）应跳过；后续块正常
	html := `<div class="result-content" data-i="0"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fhot.com%2F">热搜</a></div>
<div class="result-content" data-i="1"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Freal.com%2F">真实</a></div>`
	out := parseToutiao(html, 10)
	if len(out.Results) != 1 || out.Results[0].URL != "https://real.com/" {
		t.Errorf("热搜块应跳过: %+v", out.Results)
	}
}

func TestParseToutiaoJumpURL(t *testing.T) {
	// jump 链接带 url= 参数 → 解码出真实 URL
	html := `<div class="result-content" data-i="0"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fhot.com%2F">热搜</a></div>
<div class="result-content" data-i="1"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fgo.dev%2Fblog">Go Blog</a></div>`
	out := parseToutiao(html, 10)
	if len(out.Results) != 1 || out.Results[0].URL != "https://go.dev/blog" {
		t.Errorf("jump url 应解码: %+v", out.Results)
	}
}

func TestParseToutiaoDedup(t *testing.T) {
	html := `<div class="result-content" data-i="1"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fa.com%2F">A</a></div>
<div class="result-content" data-i="2"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fa.com%2F">A2</a></div>`
	out := parseToutiao(html, 10)
	if len(out.Results) != 1 {
		t.Errorf("去重应 1 条，得 %d", len(out.Results))
	}
}

func TestParseToutiaoMax(t *testing.T) {
	html := `<div class="result-content" data-i="1"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fa.com%2F">A</a></div>
<div class="result-content" data-i="2"><a href="https://sou.toutiao.com/search/jump?url=https%3A%2F%2Fb.com%2F">B</a></div>`
	if got := len(parseToutiao(html, 1).Results); got != 1 {
		t.Errorf("max=1 应 1 条，得 %d", got)
	}
}
