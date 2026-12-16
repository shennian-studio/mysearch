package contentextract

import (
	"strings"
	"testing"
)

// 文章页：导航 + 广告 + 正文密集 → 提取正文，去导航/广告。
const articleHTML = `
<html><head><title>测试文章</title></head><body>
<nav>
  <a href="/">首页</a><a href="/about">关于</a><a href="/blog">博客</a>
  <a href="/tags">标签</a><a href="/contact">联系</a>
</nav>
<aside><a href="/ads/1">广告：XX 促销</a><a href="/ads/2">广告：YY 优惠</a></aside>
<main>
  <article>
    <h1>网页主内容提取原理</h1>
    <p>Readability 通过文本密度与链接密度打分，定位页面的主内容区。</p>
    <p>它移除广告、导航、按钮等干扰，只保留可读正文。</p>
    <p>核心启发式是文本长度减去链接内文本长度，防止链接密集区域误判。</p>
    <p>本文用于验证独立包能正确提取正文并去掉干扰区块。</p>
  </article>
</main>
<footer>版权所有</footer>
</body></html>
`

func TestExtractArticle(t *testing.T) {
	r := Extract(articleHTML, "https://example.com/post")
	if !r.OK {
		t.Fatalf("文章页应 OK=true")
	}
	low := strings.ToLower(r.HTML)
	// 应含正文标题
	if !strings.Contains(low, "网页主内容提取原理") && !strings.Contains(low, "readability") {
		t.Errorf("正文未保留: %q", r.HTML)
	}
	// 应去掉导航链接
	for _, noise := range []string{"/about", "/tags", "/contact", "促销", "版权所有"} {
		if strings.Contains(r.HTML, noise) {
			t.Errorf("干扰内容未去除 [%s]: %q", noise, r.HTML)
		}
	}
}

// 纯导航首页（无正文）→ OK=false，调用方回退全文。
const navOnlyHTML = `
<html><head><title>导航站</title></head><body>
<nav>
  <a href="/a">频道A</a><a href="/b">频道B</a><a href="/c">频道C</a>
  <a href="/d">频道D</a><a href="/e">频道E</a><a href="/f">频道F</a>
</nav>
</body></html>
`

func TestExtractNavOnlyFallsBack(t *testing.T) {
	r := Extract(navOnlyHTML, "https://example.com/")
	if r.OK {
		t.Errorf("纯导航页应 OK=false（回退全文），得 %q", r.HTML)
	}
}

func TestExtractEmptyOrBad(t *testing.T) {
	if r := Extract("", "https://x.com"); r.OK {
		t.Errorf("空 HTML 应 OK=false")
	}
	// 不可解析的 URL 不 panic
	if r := Extract("<html><body><p>文本</p></body></html>", "://bad"); r.OK {
		// 单段文本可能被 readability 判为不可读或可读，这里只断言不 panic
		_ = r
	}
}
