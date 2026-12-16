package so360

import (
	"strings"
	"testing"
)

// 正常块 + 广告块 + 字典块：只留正常，URL 取 data-mdurl 真实地址。
const so360Fixture = `
<ul>
<li class="res-list"><h3><a data-mdurl="https://real.example.com/good" href="/link?m=abc">360 正常结果标题</a></h3><span>这是摘要</span></li>
<li class="res-list"><h3><a data-mdurl="https://ad.example.com" href="/link?m=ad">360 推广块</a></h3></li>
<li class="res-list"><h3><a data-mdurl="https://dict.example.com" href="/link?m=d">FEX 的翻译</a></h3></li>
</ul>
`

func TestParse360FiltersAdAndDict(t *testing.T) {
	out := parse360(so360Fixture, 10)
	if len(out.Results) != 1 {
		t.Fatalf("期望 1 条（广告+字典被滤），得 %d: %+v", len(out.Results), out.Results)
	}
	r := out.Results[0]
	if r.Title != "360 正常结果标题" {
		t.Errorf("标题解析错: %q", r.Title)
	}
	if r.URL != "https://real.example.com/good" {
		t.Errorf("应取 data-mdurl 真实地址: %q", r.URL)
	}
	if !strings.Contains(r.Snippet, "这是摘要") {
		t.Errorf("摘要未解析: %q", r.Snippet)
	}
}

func TestParse360HrefFallback(t *testing.T) {
	// 无 data-mdurl → 回退 h3 内 href
	html := `<li class="res-list"><h3><a href="https://fallback.example.com/p">无 mdurl 结果</a></h3></li>`
	out := parse360(html, 10)
	if len(out.Results) != 1 || out.Results[0].URL != "https://fallback.example.com/p" {
		t.Errorf("href 回退错: %+v", out.Results)
	}
}

func TestParse360MaxAndEmpty(t *testing.T) {
	if out := parse360("", 10); len(out.Results) != 0 {
		t.Errorf("空页面应 0 条: %d", len(out.Results))
	}
	out := parse360(so360Fixture, 1)
	if len(out.Results) != 1 {
		t.Errorf("max=1 应 1 条: %d", len(out.Results))
	}
}

func TestExtract360URLPriority(t *testing.T) {
	// data-mdurl 优先于 href
	got := extract360URL(`<a data-mdurl="https://m.example.com" href="/link?m=x">t</a>`)
	if got != "https://m.example.com" {
		t.Errorf("mdurl 优先错: %q", got)
	}
	got = extract360URL(`<a href="/link?m=x">t</a>`)
	if got != "/link?m=x" {
		t.Errorf("href 回退错: %q", got)
	}
}
