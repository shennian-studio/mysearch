package fetch

// markdown.go attr/collapseSpace/cleanMarkdown 直接补测。

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestAttr(t *testing.T) {
	tok := html.Token{Attr: []html.Attribute{{Key: "href", Val: "https://x.com"}}}
	if got := attr(tok, "href"); got != "https://x.com" {
		t.Errorf("href = %q", got)
	}
	// 大小写不敏感
	if got := attr(tok, "HREF"); got != "https://x.com" {
		t.Errorf("HREF = %q", got)
	}
	// 未命中 → ""
	if got := attr(tok, "src"); got != "" {
		t.Errorf("src 应为空, got %q", got)
	}
}

func TestCollapseSpace(t *testing.T) {
	got := collapseSpace("a  b\t c\n\rd")
	if got != "a b c d" {
		t.Errorf("collapseSpace = %q", got)
	}
	if got := collapseSpace(""); got != "" {
		t.Errorf("空应空, got %q", got)
	}
}

func TestCleanMarkdown(t *testing.T) {
	// 3+ 连续空行压成不超过 2
	got := cleanMarkdown("a\n\n\n\n\nb")
	if strings.Count(got, "\n\n\n") != 0 {
		t.Errorf("不应有 3 连空行: %q", got)
	}
	// 行尾空格去除（尾随换行被 TrimSpace 收尾）
	got = cleanMarkdown("a  \n b \n")
	if got != "a\n b" {
		t.Errorf("cleanMarkdown = %q", got)
	}
}
