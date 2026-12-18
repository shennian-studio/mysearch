package shenma

// Provider getter 与 jsonField 边界补测。

import "testing"

func TestProviderMeta(t *testing.T) {
	p := &Provider{}
	if p.ID() != "shenma-moli" {
		t.Errorf("ID: %q", p.ID())
	}
	if p.Label() == "" {
		t.Error("Label 非空")
	}
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
}

func TestJSONFieldMissing(t *testing.T) {
	if got := jsonField(`{"a":"b"}`, "nope"); got != "" {
		t.Errorf("无 key 应空: %q", got)
	}
}

func TestJSONFieldEscapedQuote(t *testing.T) {
	// 值内转义引号 → 不应提前截断
	got := jsonField(`{"article_title":"a\"b","norm_url":"https://x.com"}`, "article_title")
	if got != `a\"b` {
		t.Errorf("转义引号: %q", got)
	}
}
