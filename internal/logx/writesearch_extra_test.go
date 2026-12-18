package logx

// writeSearch 坏路径（写失败）补测。

import (
	"testing"
)

func TestWriteSearchBadDir(t *testing.T) {
	l := New("/nonexistent-dir/logs")
	l.SetLevel(Info)
	l.Search("q", "ddg", 200, 5, "")
	// 空级别（过滤）分支
	l2 := New(t.TempDir())
	l2.SetLevel(Error)
	l2.Search("q", "ddg", 200, 5, "") // info < error → 跳过
}

func TestLevelNil(t *testing.T) {
	var l *Logger
	if l.Level() != Info {
		t.Errorf("nil Level 应 Info")
	}
}
