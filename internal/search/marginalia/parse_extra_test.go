package marginalia

// Provider getter 与 parseMarginalia 边界补测。

import (
	"testing"
)

func TestProviderMeta(t *testing.T) {
	p := New()
	if p.ID() != "marginalia-moli" {
		t.Errorf("ID: %q", p.ID())
	}
	if p.Label() == "" {
		t.Error("Label 非空")
	}
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
}

func TestParseMarginaliaMore(t *testing.T) {
	html := `<div class="bg-white dark:bg-gray-800">
  <a href="https://go.dev/blog">The Go Blog</a>
</div></div>
<div class="bg-white dark:bg-gray-800">
  <a href="https://rust-lang.org/">Rust</a>
</div></div>`
	out := parseMarginalia(html, 10)
	if len(out.Results) != 2 {
		t.Fatalf("want 2, got %d", len(out.Results))
	}
	if out.Results[0].URL != "https://go.dev/blog" {
		t.Errorf("url: %q", out.Results[0].URL)
	}
	if out.Results[0].Title != "The Go Blog" {
		t.Errorf("title: %q", out.Results[0].Title)
	}
}

func TestParseMarginaliaFilter(t *testing.T) {
	// fa-filter 侧栏块 → 跳过
	html := `<div class="bg-white dark:bg-gray-800"><i class="fa-filter"></i><a href="https://x.com/">Filter</a></div></div>
<div class="bg-white dark:bg-gray-800"><a href="https://y.com/">真实</a></div></div>`
	out := parseMarginalia(html, 10)
	if len(out.Results) != 1 || out.Results[0].URL != "https://y.com/" {
		t.Errorf("filter 应跳过: %+v", out.Results)
	}
}

func TestParseMarginaliaSkipMarginaliaDomains(t *testing.T) {
	// 站内 / 归档链接 → 跳过
	html := `<div class="bg-white dark:bg-gray-800"><a href="https://search.marginalia.nu/x">站内</a></div></div>
<div class="bg-white dark:bg-gray-800"><a href="https://web.archive.org/web/x">归档</a></div></div>
<div class="bg-white dark:bg-gray-800"><a href="https://ok.com/">正常</a></div></div>`
	out := parseMarginalia(html, 10)
	if len(out.Results) != 1 || out.Results[0].URL != "https://ok.com/" {
		t.Errorf("站内/归档应跳过: %+v", out.Results)
	}
}

func TestParseMarginaliaDedup(t *testing.T) {
	html := `<div class="bg-white dark:bg-gray-800"><a href="https://ok.com/">重复</a></div></div>
<div class="bg-white dark:bg-gray-800"><a href="https://ok.com/">重复2</a></div></div>`
	out := parseMarginalia(html, 10)
	if len(out.Results) != 1 {
		t.Errorf("去重应 1 条，得 %d", len(out.Results))
	}
}

func TestParseMarginaliaMax(t *testing.T) {
	html := `<div class="bg-white dark:bg-gray-800"><a href="https://a.com/">A</a></div></div>
<div class="bg-white dark:bg-gray-800"><a href="https://b.com/">B</a></div></div>`
	if got := len(parseMarginalia(html, 1).Results); got != 1 {
		t.Errorf("max=1 应 1 条，得 %d", got)
	}
}
