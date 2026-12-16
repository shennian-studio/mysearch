package so360

import "testing"

// TestParse360UsesDataMdurl 360 把真实地址放在 data-mdurl，href 是加密跳转链
//（so.com/link?m=...，点开是 hao.360.com 中转页）。解析必须优先用 data-mdurl。
func TestParse360UsesDataMdurl(t *testing.T) {
	html := `<li class="res-list">
		<h3 class="res-title">
			<a href="https://www.so.com/link?m=ENCRYPTED" data-mdurl="https://blog.csdn.net/x/article/9">真实标题</a>
		</h3>
		<p class="res-desc">摘要内容</p>
	</li>`
	out := parse360(html, 5)
	if len(out.Results) != 1 {
		t.Fatalf("结果数 = %d, want 1", len(out.Results))
	}
	if got := out.Results[0].URL; got != "https://blog.csdn.net/x/article/9" {
		t.Errorf("URL = %q, want https://blog.csdn.net/x/article/9", got)
	}
}

// TestParse360FallbackToHref 没有 data-mdurl 时退回 href。
func TestParse360FallbackToHref(t *testing.T) {
	html := `<li class="res-list">
		<h3 class="res-title"><a href="https://example.com/plain">标题</a></h3>
	</li>`
	out := parse360(html, 5)
	if len(out.Results) != 1 {
		t.Fatalf("结果数 = %d, want 1", len(out.Results))
	}
	if got := out.Results[0].URL; got != "https://example.com/plain" {
		t.Errorf("URL = %q", got)
	}
}

// TestParse360SkipsDictionary 字典页应被过滤。
func TestParse360SkipsDictionary(t *testing.T) {
	html := `<li class="res-list">
		<h3 class="res-title"><a data-mdurl="https://dict.youdao.com/fex">fex 是什么意思_在线翻译</a></h3>
	</li>
	<li class="res-list">
		<h3 class="res-title"><a data-mdurl="https://example.com/tech">技术文章</a></h3>
	</li>`
	out := parse360(html, 5)
	if len(out.Results) != 1 {
		t.Fatalf("结果数 = %d, want 1", len(out.Results))
	}
	if got := out.Results[0].URL; got != "https://example.com/tech" {
		t.Errorf("URL = %q", got)
	}
}
