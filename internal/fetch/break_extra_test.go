package fetch

// mdWriter.breakLine/breakBlock 边界补测。

import "testing"

func TestBreakLine(t *testing.T) {
	// wrote=false → 不写
	w := &mdWriter{}
	w.breakLine()
	if w.b.String() != "" {
		t.Errorf("未写过不应输出: %q", w.b.String())
	}
	// wrote=true, last!='\n' → 补换行
	w2 := &mdWriter{}
	w2.wrote = true
	w2.write("abc")
	w2.breakLine()
	if w2.b.String() != "abc\n" {
		t.Errorf("应补换行: %q", w2.b.String())
	}
	// wrote=true, last=='\n' → 不补
	w3 := &mdWriter{}
	w3.wrote = true
	w3.write("abc\n")
	w3.breakLine()
	if w3.b.String() != "abc\n" {
		t.Errorf("已有换行不补: %q", w3.b.String())
	}
}

func TestBreakBlock(t *testing.T) {
	// wrote=false → 不写
	w := &mdWriter{}
	w.breakBlock()
	if w.b.String() != "" {
		t.Errorf("未写过不应输出: %q", w.b.String())
	}
	// quoteDepth>0 → breakLine（单换行）
	w2 := &mdWriter{}
	w2.wrote = true
	w2.quoteDepth = 1
	w2.write("abc")
	w2.breakBlock()
	if w2.b.String() != "abc\n" {
		t.Errorf("引用内部应单换行: %q", w2.b.String())
	}
	// last=='\n' → 补一个空行
	w3 := &mdWriter{}
	w3.wrote = true
	w3.write("abc\n")
	w3.breakBlock()
	if w3.b.String() != "abc\n\n" {
		t.Errorf("应补空行: %q", w3.b.String())
	}
	// 一般 → 两个换行
	w4 := &mdWriter{}
	w4.wrote = true
	w4.write("abc")
	w4.breakBlock()
	if w4.b.String() != "abc\n\n" {
		t.Errorf("应两个换行: %q", w4.b.String())
	}
}
