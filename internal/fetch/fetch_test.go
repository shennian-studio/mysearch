package fetch

import (
	"strings"
	"testing"
)

func TestExtractText(t *testing.T) {
	src := `<html><head><title>  测试 标题  </title></head>
<body>
<nav>导航栏不应出现</nav>
<h1>大标题</h1>
<p>这是正文第一段，
含   多余空白。</p>
<script>var x = "脚本不该出现";</script>
<style>.cls{color:red}</style>
<div><p>第二段 正文。</p></div>
<footer>页脚不该出现</footer>
<pre>  代码块   </pre>
</body></html>`

	got := ExtractText(src)

	// 正文保留
	for _, want := range []string{"大标题", "正文第一段", "多余空白", "第二段 正文", "代码块"} {
		if !strings.Contains(got, want) {
			t.Errorf("ExtractText 缺少正文片段 %q\n结果:\n%s", want, got)
		}
	}
	// 非正文被剔除
	for _, bad := range []string{"导航栏", "脚本不该出现", "页脚", "color:red", "var x"} {
		if strings.Contains(got, bad) {
			t.Errorf("ExtractText 不该包含 %q\n结果:\n%s", bad, got)
		}
	}
	// 空白被压缩（正文内不应有连续空白）
	if strings.Contains(got, "  ") || strings.Contains(got, "\n\n") {
		t.Errorf("ExtractText 未压缩空白:\n%s", got)
	}
}

func TestExtractTitle(t *testing.T) {
	if got := ExtractTitle(`<html><head><title>  测试 标题  </title></head></html>`); got != "测试 标题" {
		t.Errorf("ExtractTitle = %q", got)
	}
	if got := ExtractTitle(`<html><head><script>x</script></head></html>`); got != "" {
		t.Errorf("无 title 时应为空，得到 %q", got)
	}
}

func TestExtractTextEmpty(t *testing.T) {
	if got := ExtractText(""); got != "" {
		t.Errorf("空输入应为空，得到 %q", got)
	}
}
