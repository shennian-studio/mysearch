package logx

// JSONL 日志器测试：写入、级别过滤、Tail、Clear、Files、nil 安全。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newLogger(t *testing.T) *Logger {
	t.Helper()
	return New(t.TempDir())
}

func TestWriteAndTail(t *testing.T) {
	l := newLogger(t)
	l.System(Info, "第一条", map[string]any{"k": "v"})
	l.System(Error, "第二条", map[string]any{"n": 2})

	ents, ok := l.Tail("system", 10)
	if !ok {
		t.Fatal("Tail 应成功")
	}
	if len(ents) != 2 {
		t.Fatalf("应有 2 条，实际 %d", len(ents))
	}
	if ents[0].Msg != "第一条" {
		t.Errorf("Msg = %q", ents[0].Msg)
	}
	if ents[0].Fields["k"] != "v" {
		t.Errorf("Fields = %v", ents[0].Fields)
	}
	if ents[1].Level != "error" {
		t.Errorf("Level = %q", ents[1].Level)
	}
}

func TestTailLimit(t *testing.T) {
	l := newLogger(t)
	for i := 0; i < 10; i++ {
		l.System(Info, "消息", nil)
	}
	ents, _ := l.Tail("system", 3)
	if len(ents) != 3 {
		t.Errorf("Tail(3) 应返回 3 条，实际 %d", len(ents))
	}
	// 保留最后的（最近的）
	if ents[len(ents)-1].Msg != "消息" {
		t.Errorf("应保留最近的条目")
	}
}

func TestTailMissingFile(t *testing.T) {
	l := newLogger(t)
	if _, ok := l.Tail("nope", 10); ok {
		t.Error("不存在的文件应返回 false")
	}
}

func TestSearchLogging(t *testing.T) {
	l := newLogger(t)
	l.Search("golang", "bing", 200, 123, "")
	l.Search("失败查询", "duckduckgo", 500, 45, "超时")

	ents, ok := l.Tail("search", 10)
	if !ok {
		t.Fatal("search.log 应存在")
	}
	if len(ents) != 2 {
		t.Fatalf("应有 2 条，实际 %d", len(ents))
	}
	if ents[0].Query != "golang" {
		t.Errorf("Query = %q", ents[0].Query)
	}
	if ents[0].Fields["status"] != float64(200) {
		t.Errorf("status = %v", ents[0].Fields["status"])
	}
	// 有错误消息时应记录 error 字段
	if ents[1].Fields["error"] != "超时" {
		t.Errorf("error 字段 = %v", ents[1].Fields["error"])
	}
}

func TestLevelFiltering(t *testing.T) {
	l := newLogger(t)
	l.SetLevel(Error) // 只记 error
	l.System(Info, "不该被记录", nil)
	l.System(Error, "应该被记录", nil)

	ents, _ := l.Tail("system", 10)
	if len(ents) != 1 {
		t.Fatalf("只应记录 1 条，实际 %d: %+v", len(ents), ents)
	}
	if ents[0].Msg != "应该被记录" {
		t.Errorf("Msg = %q", ents[0].Msg)
	}
	if l.Level() != Error {
		t.Errorf("Level() = %v, want Error", l.Level())
	}
}

func TestClear(t *testing.T) {
	l := newLogger(t)
	l.System(Info, "x", nil)
	l.System(Info, "y", nil)
	if err := l.Clear("system"); err != nil {
		t.Fatalf("Clear 失败: %v", err)
	}
	ents, _ := l.Tail("system", 10)
	if len(ents) != 0 {
		t.Errorf("清空后应无条目，实际 %d", len(ents))
	}
}

func TestClearAll(t *testing.T) {
	l := newLogger(t)
	l.System(Info, "x", nil)
	l.Search("q", "p", 200, 1, "")
	if err := l.Clear("all"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"system", "search"} {
		ents, _ := l.Tail(f, 10)
		if len(ents) != 0 {
			t.Errorf("%s 清空后应无条目，实际 %d", f, len(ents))
		}
	}
}

func TestFiles(t *testing.T) {
	l := newLogger(t)
	l.System(Info, "x", nil)
	l.Search("q", "p", 200, 1, "")
	files := l.Files()
	if len(files) != 2 {
		t.Fatalf("应有 2 个日志文件，实际 %v", files)
	}
	// 排序稳定
	if files[0] != "search" || files[1] != "system" {
		t.Errorf("Files = %v（应排序）", files)
	}
}

func TestNilLoggerSafe(t *testing.T) {
	var l *Logger
	// nil logger 的方法不应 panic
	l.System(Info, "x", nil)
	l.Search("q", "p", 200, 1, "")
	l.SetLevel(Error)
	if _, ok := l.Tail("system", 10); ok {
		t.Error("nil logger 的 Tail 应返回 false")
	}
	if err := l.Clear("system"); err == nil {
		t.Error("nil logger 的 Clear 应返回错误")
	}
	if len(l.Files()) != 0 {
		t.Error("nil logger 的 Files 应返回空")
	}
}

func TestLogFileIsJSONL(t *testing.T) {
	dir := t.TempDir()
	l := New(dir)
	l.System(Info, "结构化", map[string]any{"a": 1})
	b, err := os.ReadFile(filepath.Join(dir, "system.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("应有 1 行，实际 %d", len(lines))
	}
	if !strings.HasPrefix(lines[0], "{") {
		t.Errorf("每行应是 JSON，实际 %q", lines[0])
	}
}
