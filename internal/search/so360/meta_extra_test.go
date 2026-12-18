package so360

// Provider getter 与 parse360/splitResList/extract360URL 剩余分支补测。

import (
	"strings"
	"testing"
)

func TestProviderMeta(t *testing.T) {
	p := &Provider{}
	if p.ID() != "so360-moli" {
		t.Errorf("ID: %q", p.ID())
	}
	if p.Label() == "" {
		t.Error("Label 非空")
	}
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
}

func TestSplitResListEmpty(t *testing.T) {
	if blocks := splitResList("<html></html>"); len(blocks) != 0 {
		t.Errorf("空页面应 0 块，得 %d", len(blocks))
	}
}

func TestParse360SnippetTruncate(t *testing.T) {
	long := strings.Repeat("x", 300)
	html := `<li class="res-list"><h3><a data-mdurl="https://ok.com/">标题</a></h3><span>` + long + `</span></li>`
	out := parse360(html, 10)
	if len(out.Results) != 1 {
		t.Fatalf("应 1 条，得 %d", len(out.Results))
	}
	if len(out.Results[0].Snippet) > 200 {
		t.Errorf("摘要应截断到 200，得 %d", len(out.Results[0].Snippet))
	}
}

func TestExtract360URLAmp(t *testing.T) {
	got := extract360URL(`<a data-mdurl="https://a.com/?x=1&amp;y=2" href="/l">t</a>`)
	if strings.Contains(got, "&amp;") {
		t.Errorf("应替换 &amp;: %q", got)
	}
}

func TestParse360SkipEmpty(t *testing.T) {
	// 无 h3 块 → 跳过
	html := `<li class="res-list"><span>no h3</span></li>
<li class="res-list"><h3><a data-mdurl="https://ok.com/">正常</a></h3></li>`
	out := parse360(html, 10)
	if len(out.Results) != 1 {
		t.Errorf("无 h3 应跳过，得 %d: %+v", len(out.Results), out.Results)
	}
}
