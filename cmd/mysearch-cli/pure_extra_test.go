package main

// CLI 纯函数补测：parseGlobals 错误分支、findCommand、parseInt、envOr、help 输出。

import (
	"bytes"
	"os"
	"testing"
)

func TestParseGlobalsMissingValues(t *testing.T) {
	// --base-url 缺值
	if _, _, err := parseGlobals([]string{"--base-url"}); err == nil {
		t.Error("--base-url 缺值应报错")
	}
	// --token 缺值
	if _, _, err := parseGlobals([]string{"--token"}); err == nil {
		t.Error("--token 缺值应报错")
	}
	// --timeout 缺值
	if _, _, err := parseGlobals([]string{"--timeout"}); err == nil {
		t.Error("--timeout 缺值应报错")
	}
	// --timeout 非法值
	if _, _, err := parseGlobals([]string{"--timeout", "abc"}); err == nil {
		t.Error("--timeout 非数字应报错")
	}
	if _, _, err := parseGlobals([]string{"--timeout=abc"}); err == nil {
		t.Error("--timeout= 非数字应报错")
	}
	// 无子命令但 flag 用尽 → rest 空
	g, rest, err := parseGlobals([]string{"--pretty"})
	if err != nil || g == nil || len(rest) != 0 {
		t.Errorf("rest 应空: %v %v", rest, err)
	}
}

func TestParseInt(t *testing.T) {
	if n, err := parseInt("123"); err != nil || n != 123 {
		t.Errorf("parseInt(123) = %d %v", n, err)
	}
	if _, err := parseInt(""); err == nil {
		t.Error("空应报错")
	}
	if _, err := parseInt("-1"); err == nil {
		t.Error("负号应报错")
	}
	if _, err := parseInt("12a"); err == nil {
		t.Error("含字母应报错")
	}
}

func TestEnvOr(t *testing.T) {
	t.Setenv("MYSEARCH_URL", "http://from-env:9")
	if got := envOr("MYSEARCH_URL", "def"); got != "http://from-env:9" {
		t.Errorf("envOr 应取 env: %q", got)
	}
	if got := envOr("MYSEARCH_UNSET_XYZ", "def"); got != "def" {
		t.Errorf("envOr 空应默认: %q", got)
	}
}

func TestFindCommandByAlias(t *testing.T) {
	c := findCommand("help")
	if c != nil {
		t.Errorf("help 不是注册命令, got %v", c)
	}
	// 注册的命令（search 一定在）
	c = findCommand("search")
	if c == nil || c.Name != "search" {
		t.Errorf("findCommand(search) = %v", c)
	}
}

func TestHelpOutputs(t *testing.T) {
	// 捕获 stdout
	var buf bytes.Buffer
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	showHelp()
	_ = w.Close()
	os.Stdout = old
	_, _ = buf.ReadFrom(r)
	if !bytes.Contains(buf.Bytes(), []byte("mysearch-cli")) {
		t.Error("showHelp 应含标题")
	}
	if !bytes.Contains(buf.Bytes(), []byte("search")) {
		t.Error("showHelp 应列命令")
	}
}
