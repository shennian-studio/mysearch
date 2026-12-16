package logx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLevel(t *testing.T) {
	cases := []struct {
		in   string
		want Level
	}{
		{"debug", Debug}, {"DEBUG", Debug}, {"error", Error},
		{"warn", Warn}, {"warning", Warn}, {"silent", Silent},
		{"", Info}, {"info", Info}, {"garbage", Info},
	}
	for _, c := range cases {
		if got := ParseLevel(c.in); got != c.want {
			t.Errorf("ParseLevel(%q)=%v 期望 %v", c.in, got, c.want)
		}
	}
}

func TestLevelStringRoundTrip(t *testing.T) {
	for _, lv := range []Level{Silent, Error, Warn, Info, Debug} {
		if ParseLevel(lv.String()) != lv {
			t.Errorf("roundtrip %v 失败", lv)
		}
	}
}

// New + Search 写日志文件（临时目录），Files 可列出。
func TestLoggerWritesSearchLog(t *testing.T) {
	dir := t.TempDir()
	l := New(dir)
	l.Search("FEX 转译", "sogou-moli-1", 200, 42, "")
	if len(l.Files()) == 0 {
		t.Fatalf("应生成日志文件")
	}
	// 日志文件应含查询内容
	p := filepath.Join(dir, l.Files()[0]+".log")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读日志: %v", err)
	}
	if !strings.Contains(string(b), "FEX 转译") {
		t.Errorf("日志应含查询: %s", b)
	}
}
