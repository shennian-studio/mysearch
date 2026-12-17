package main

// mysearch 主入口的可测逻辑：搜索库路径解析（历史坑：从哪启动决定库在哪）。

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveLibPathRelativeToConfigDir(t *testing.T) {
	// 相对路径应基于配置文件所在目录，而不是进程 cwd
	got := resolveLibPath("search_lib.db", "/opt/mysearch/config.json")
	want := filepath.Join("/opt/mysearch", "search_lib.db")
	if got != want {
		t.Errorf("resolveLibPath = %q, want %q", got, want)
	}
	if !filepath.IsAbs(got) {
		t.Error("结果应为绝对路径")
	}
}

func TestResolveLibPathAbsoluteUnchanged(t *testing.T) {
	in := "/data/custom/other.db"
	got := resolveLibPath(in, "/opt/mysearch/config.json")
	if got != in {
		t.Errorf("绝对路径应原样返回，实际 %q", got)
	}
}

func TestResolveLibPathEmptyUsesDefault(t *testing.T) {
	got := resolveLibPath("", "/opt/mysearch/config.json")
	if !strings.HasSuffix(got, "search_lib.db") {
		t.Errorf("空路径应默认 search_lib.db，实际 %q", got)
	}
	if !strings.HasPrefix(got, "/opt/mysearch") {
		t.Errorf("应基于配置目录解析，实际 %q", got)
	}
}

func TestResolveLibPathNestedRelative(t *testing.T) {
	got := resolveLibPath("data/sub/lib.db", "/srv/app/config.json")
	want := filepath.Join("/srv/app", "data/sub/lib.db")
	if got != want {
		t.Errorf("resolveLibPath = %q, want %q", got, want)
	}
}
