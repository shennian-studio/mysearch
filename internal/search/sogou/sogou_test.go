package sogou

import "testing"

// TestParseSogouNewReactLayout 覆盖新版搜狗（React 渲染）结构：
// h3 内的 <a> 里还嵌 <div>，块不能按非贪婪 </div> 截断；摘要类名带哈希后缀。
func TestParseSogouNewReactLayout(t *testing.T) {
	html := `<div class="vrwrap" data-reactroot="">
		<h3 class="vr-title">
			<a target="_blank" href="https://blog.csdn.net/x/article/1" class="link__saLink">
				<div class="mark-red__content_68b7"><em>FEX</em> 转译</div>
			</a>
		</h3>
		<div class="base-ellipsis clamp2 card_normal_result__summary_1a50">跨架构兼容层实战摘要</div>
		<a href="https://blog.csdn.net/x/article/1" class="citeLink">CSDN</a>
	</div>`
	out := parseSogou(html, 5)
	if len(out.Results) != 1 {
		t.Fatalf("结果数 = %d, want 1", len(out.Results))
	}
	r := out.Results[0]
	if r.URL != "https://blog.csdn.net/x/article/1" {
		t.Errorf("URL = %q", r.URL)
	}
	if r.Title != "FEX 转译" {
		t.Errorf("Title = %q", r.Title)
	}
	if r.Snippet != "跨架构兼容层实战摘要" {
		t.Errorf("Snippet = %q", r.Snippet)
	}
}

// TestParseSogouLegacyLinkLayout 覆盖老版结构：href 是 /link?url= 跳转链，
// 真实地址在同一块的 data-url（与 searxng engines/sogou.py 一致）。
func TestParseSogouLegacyLinkLayout(t *testing.T) {
	html := `<div class="vrwrap">
		<h3 class="pt"><a href="/link?url=abc123" data-url="https://example.com/real">真实标题</a></h3>
		<div class="ft">摘要内容</div>
	</div>`
	out := parseSogou(html, 5)
	if len(out.Results) != 1 {
		t.Fatalf("结果数 = %d, want 1", len(out.Results))
	}
	if got := out.Results[0].URL; got != "https://example.com/real" {
		t.Errorf("URL = %q, want https://example.com/real", got)
	}
}

// TestParseSogouSkipsAdBlock 推广块应被过滤。
func TestParseSogouSkipsAdBlock(t *testing.T) {
	html := `<div class="vrwrap">
		<h3 class="pt"><a href="https://ad.example.com/x">推广 - 品牌广告</a></h3>
	</div>
	<div class="vrwrap">
		<h3 class="pt"><a href="https://ok.example.com/y">正常结果</a></h3>
	</div>`
	out := parseSogou(html, 5)
	if len(out.Results) != 1 {
		t.Fatalf("结果数 = %d, want 1", len(out.Results))
	}
	if out.Results[0].URL != "https://ok.example.com/y" {
		t.Errorf("URL = %q", out.Results[0].URL)
	}
}
