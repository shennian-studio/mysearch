package logx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newLogger(t *testing.T) *Logger {
	t.Helper()
	l := New(filepath.Join(t.TempDir(), "logs"))
	if l == nil {
		t.Fatal("New should return logger")
	}
	return l
}

func TestParseLevel(t *testing.T) {
	cases := map[string]Level{
		"debug": Debug, "info": Info, "warn": Warn, "error": Error,
		"DEBUG": Debug, "  info ": Info, "": Info, "unknown": Info,
	}
	for in, want := range cases {
		if got := ParseLevel(in); got != want {
			t.Errorf("ParseLevel(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSearchWritesJSONL(t *testing.T) {
	l := newLogger(t)
	l.Search("go 语言", "bing", 200, 123, "")
	entries, ok := l.Tail("search", 10)
	if !ok {
		t.Fatal("tail should find search log")
	}
	if len(entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(entries))
	}
	e := entries[0]
	if e.Msg != "go 语言" {
		t.Errorf("msg = %q", e.Msg)
	}
	if e.Fields["provider"] != "bing" {
		t.Errorf("provider kv = %v", e.Fields["provider"])
	}
	if fmt.Sprint(e.Fields["status"]) != "200" {
		t.Errorf("status kv = %v", e.Fields["status"])
	}
}

func TestSearchWithError(t *testing.T) {
	l := newLogger(t)
	l.Search("q", "s", 500, 10, "boom")
	entries, _ := l.Tail("search", 10)
	if len(entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(entries))
	}
	if entries[0].Fields["error"] != "boom" {
		t.Errorf("error kv missing: %v", entries[0].Fields)
	}
}

func TestSystemLog(t *testing.T) {
	l := newLogger(t)
	l.System(Error, "炸了", map[string]any{"k": "v"})
	entries, ok := l.Tail("system", 10)
	if !ok || len(entries) != 1 {
		t.Fatalf("system log missing: %v %v", ok, entries)
	}
	if entries[0].Level != "error" {
		t.Errorf("level = %q", entries[0].Level)
	}
}

func TestFilesListsLogs(t *testing.T) {
	l := newLogger(t)
	l.Search("a", "p", 200, 1, "")
	l.System(Info, "b", nil)
	files := l.Files()
	seen := map[string]bool{}
	for _, f := range files {
		seen[f] = true
	}
	if !seen["search"] || !seen["system"] {
		t.Errorf("files should include search & system: %v", files)
	}
}

func TestTailLimit(t *testing.T) {
	l := newLogger(t)
	for i := 0; i < 10; i++ {
		l.Search("q", "p", 200, int64(i), "")
	}
	entries, _ := l.Tail("search", 3)
	if len(entries) != 3 {
		t.Fatalf("tail limit should apply, got %d", len(entries))
	}
	// 应保留最后 3 条
	if fmt.Sprint(entries[len(entries)-1].Fields["ms"]) != "9" {
		t.Errorf("tail should keep newest entries, got %v", entries[len(entries)-1].Fields)
	}
}

func TestTailMissingFile(t *testing.T) {
	l := newLogger(t)
	if _, ok := l.Tail("nope", 10); ok {
		t.Error("missing file should return false")
	}
}

func TestTailSkipsCorruptLines(t *testing.T) {
	l := newLogger(t)
	l.Search("good", "p", 200, 1, "")
	// 手工插入一行坏 JSON
	f, _ := os.OpenFile(l.path("search"), os.O_APPEND|os.O_WRONLY, 0644)
	f.WriteString("{broken json\n")
	f.Close()
	entries, _ := l.Tail("search", 10)
	if len(entries) != 1 {
		t.Errorf("corrupt line should be skipped, got %d entries", len(entries))
	}
}

func TestClear(t *testing.T) {
	l := newLogger(t)
	l.Search("a", "p", 200, 1, "")
	l.System(Info, "b", nil)
	if err := l.Clear("search"); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if entries, _ := l.Tail("search", 10); len(entries) != 0 {
		t.Errorf("cleared file should be empty, got %d", len(entries))
	}
	if entries, _ := l.Tail("system", 10); len(entries) != 1 {
		t.Error("clearing one file should not affect another")
	}
}

func TestClearAll(t *testing.T) {
	l := newLogger(t)
	l.Search("a", "p", 200, 1, "")
	l.System(Info, "b", nil)
	if err := l.Clear("all"); err != nil {
		t.Fatalf("clear all: %v", err)
	}
	for _, f := range []string{"search", "system"} {
		if entries, _ := l.Tail(f, 10); len(entries) != 0 {
			t.Errorf("%s should be empty after clear all", f)
		}
	}
}

func TestLevelFilter(t *testing.T) {
	l := newLogger(t)
	l.SetLevel(Error)
	l.Search("low", "p", 200, 1, "") // Info 级，应被过滤
	l.System(Error, "high", nil)     // Error 级，应写入
	entries, _ := l.Tail("search", 10)
	if len(entries) != 0 {
		t.Errorf("info entry should be filtered, got %d", len(entries))
	}
	se, _ := l.Tail("system", 10)
	if len(se) != 1 {
		t.Errorf("error entry should be written, got %d", len(se))
	}
	if l.Level() != Error {
		t.Errorf("level = %v", l.Level())
	}
}

func TestNilLoggerSafe(t *testing.T) {
	var l *Logger
	l.Search("q", "p", 200, 1, "") // 不应 panic
	l.System(Info, "x", nil)
	if _, ok := l.Tail("search", 10); ok {
		t.Error("nil logger tail should return false")
	}
	if err := l.Clear("all"); err == nil {
		t.Error("nil logger clear should error")
	}
}

func TestLogFileIsJSONL(t *testing.T) {
	l := newLogger(t)
	l.Search("x", "p", 200, 1, "")
	b, err := os.ReadFile(l.path("search"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for _, ln := range lines {
		if !strings.HasPrefix(strings.TrimSpace(ln), "{") {
			t.Errorf("each line should be JSON: %q", ln)
		}
	}
}
