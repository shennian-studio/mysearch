package sogou

import (
	"strings"
	"testing"
)

// 正常块 + 广告块 + 字典块 + 老版跳转块：只留正常与真实跳转。
const sogouFixture = `
<html><body>
<div class="vrwrap"><h3><a href="https://example.com/good">Go 并发原语详解</a></h3><div class="summary">sync.WaitGroup 与 channel 的取舍</div></div>
<div class="vrwrap"><h3><a href="https://example.com/ad">某某厂商推广</a></h3></div>
<div class="vrwrap"><h3><a href="https://example.com/dict">FEX 的翻译</a></h3></div>
<div class="vrwrap"><h3><a href="/link?url=abc123">老版跳转标题</a></h3></div>
</body></html>
`

func TestParseSogouFiltersAdAndDict(t *testing.T) {
	out := parseSogou(sogouFixture, 10)
	if len(out.Results) != 2 {
		t.Fatalf("期望 2 条（正常+跳转），得 %d: %+v", len(out.Results), out.Results)
	}
	// 正常块：标题与 URL 保留
	r := out.Results[0]
	if r.Title != "Go 并发原语详解" || r.URL != "https://example.com/good" {
		t.Errorf("正常块解析错: %+v", r)
	}
	if !strings.Contains(r.Snippet, "sync.WaitGroup") {
		t.Errorf("摘要未解析: %q", r.Snippet)
	}
	// 广告块（含"推广"）应被跳过，字典块（含"的翻译"）应被跳过
	for _, r := range out.Results {
		if strings.Contains(r.Title, "推广") || strings.Contains(r.Title, "翻译") {
			t.Errorf("广告/字典块未被过滤: %+v", r)
		}
	}
}

func TestParseSogouOldLinkRewrite(t *testing.T) {
	out := parseSogou(sogouFixture, 10)
	// 老版跳转：/link?url= 且无 data-url → 拼成搜狗绝对跳转地址
	found := false
	for _, r := range out.Results {
		if r.Title == "老版跳转标题" {
			found = true
			if r.URL != "https://www.sogou.com/link?url=abc123" {
				t.Errorf("跳转 URL 未拼绝对: %q", r.URL)
			}
		}
	}
	if !found {
		t.Fatalf("老版跳转块丢失")
	}
}

func TestParseSogouMaxLimit(t *testing.T) {
	out := parseSogou(sogouFixture, 1)
	if len(out.Results) != 1 {
		t.Errorf("max=1 应只回 1 条，得 %d", len(out.Results))
	}
}

func TestParseSogouNoVrwrapFallsBackH3(t *testing.T) {
	// 无 vrwrap 块 → parseByH3 回退，且过滤标题含"广告"
	html := `<h3><a href="https://example.com/a">普通标题</a></h3><h3><a href="https://example.com/b">某广告标题</a></h3>`
	out := parseSogou(html, 10)
	if len(out.Results) != 1 {
		t.Fatalf("回退应得 1 条（广告被滤），得 %d: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].Title != "普通标题" {
		t.Errorf("回退解析错: %+v", out.Results[0])
	}
}

func TestExtractSogouURLDataURL(t *testing.T) {
	// 跳转链 + data-url → 返回真实地址
	block := `<a href="/link?url=x"><h3>t</h3></a><a data-url="https://real.example.com/p" href="/link?url=x"></a>`
	got := extractSogouURL(`<a href="/link?url=x">t</a>`, block)
	if got != "https://real.example.com/p" {
		t.Errorf("data-url 提取错: %q", got)
	}
}

func TestParseSogouEmptyURLOrTitleSkipped(t *testing.T) {
	html := `<div class="vrwrap"><h3><a href="#">锚点</a></h3></div><div class="vrwrap"><h3><a href="https://example.com/ok">正常</a></h3></div>`
	out := parseSogou(html, 10)
	if len(out.Results) != 1 {
		t.Fatalf("# 锚点应被滤，得 %d", len(out.Results))
	}
}
