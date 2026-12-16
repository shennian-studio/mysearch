package memory

import (
	"strings"
	"testing"
)

// SemanticKey 归一化：大小写/空白/尾部标点折叠；extra 排序稳定。
func TestSemanticKeyNormalizes(t *testing.T) {
	a := SemanticKey("  FEX 转译  ", nil)
	b := SemanticKey("fex 转译", nil)
	if a != b {
		t.Errorf("归一化不等: %s vs %s", a, b)
	}
	// 尾部标点被裁
	c := SemanticKey("FEX 转译。！？", nil)
	if a != c {
		t.Errorf("标点未裁: %s vs %s", a, c)
	}
	// extra 顺序无关
	e1 := SemanticKey("q", map[string]string{"b": "1", "a": "2"})
	e2 := SemanticKey("q", map[string]string{"a": "2", "b": "1"})
	if e1 != e2 {
		t.Errorf("extra 顺序应无关")
	}
	// extra 空值忽略
	e3 := SemanticKey("q", map[string]string{"a": ""})
	e4 := SemanticKey("q", nil)
	if e3 != e4 {
		t.Errorf("空 extra 应忽略")
	}
}

func TestNormalize(t *testing.T) {
	cases := []struct{ in, want string }{
		{"  Hello   World  ", "hello world"},
		{"FEX转译。", "fex转译"},
		{"  ", ""},
		{"A,B.C!", "a,b.c"}, // 内部标点保留，仅尾部裁
	}
	for _, c := range cases {
		if got := normalize(c.in); got != c.want {
			t.Errorf("normalize(%q)=%q 期望 %q", c.in, got, c.want)
		}
	}
}

// tokenizeCJK：中文按单字切，ASCII 词保持整体小写。
func TestTokenizeCJK(t *testing.T) {
	got := tokenizeCJK("FEX转译 教程")
	if got != "fex 转 译 教 程" {
		t.Errorf("tokenizeCJK=%q 期望 %q", got, "fex 转 译 教 程")
	}
	got = tokenizeCJK("Go并发")
	if got != "go 并 发" {
		t.Errorf("tokenizeCJK=%q", got)
	}
	if !strings.Contains(tokenizeCJK("テスト"), "テ") {
		t.Errorf("假名应切单字")
	}
}

func TestIsCJK(t *testing.T) {
	if !isCJK('中') || !isCJK('あ') || !isCJK('カ') || !isCJK('한') {
		t.Errorf("CJK 判定漏")
	}
	if isCJK('a') || isCJK('1') || isCJK(' ') {
		t.Errorf("非 CJK 误判")
	}
}
