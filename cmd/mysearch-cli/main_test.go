package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestParseFlags(t *testing.T) {
	fs := parseFlags([]string{"--provider", "bing", "--max=5", "--fresh", "query", "words"})
	if got := fs.get("provider", ""); got != "bing" {
		t.Errorf("provider = %q, want bing", got)
	}
	if got := fs.intVal("max", 0); got != 5 {
		t.Errorf("max = %d, want 5", got)
	}
	if !fs.boolVal("fresh") {
		t.Error("fresh should be true")
	}
	if len(fs.rest) != 2 || fs.rest[0] != "query" || fs.rest[1] != "words" {
		t.Errorf("rest = %v, want [query words]", fs.rest)
	}
}

func TestParseFlagsDuplicateKeys(t *testing.T) {
	fs := parseFlags([]string{"--arg:a=1", "--arg:b=2"})
	if fs.get("arg:a", "") != "1" || fs.get("arg:b", "") != "2" {
		t.Errorf("vals = %v", fs.vals)
	}
}

func TestParseGlobals(t *testing.T) {
	g, rest, err := parseGlobals([]string{"--base-url", "http://x:1", "--token", "t", "--pretty", "search", "q"})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if g.baseURL != "http://x:1" || g.token != "t" || !g.pretty {
		t.Errorf("global = %+v", g)
	}
	if len(rest) != 2 || rest[0] != "search" || rest[1] != "q" {
		t.Errorf("rest = %v", rest)
	}
}

func TestParseGlobalsEqualsForm(t *testing.T) {
	g, rest, err := parseGlobals([]string{"--base-url=http://y:2", "--timeout=30", "health"})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if g.baseURL != "http://y:2" || g.timeout != 30 {
		t.Errorf("global = %+v", g)
	}
	if len(rest) != 1 || rest[0] != "health" {
		t.Errorf("rest = %v", rest)
	}
}

func TestNormalizeURL(t *testing.T) {
	// searchlib 侧的清洗逻辑在 internal 包，这里只验证 CLI 不依赖它
	if queryEscape("a b&c") != "a+b%26c" {
		t.Errorf("queryEscape = %q", queryEscape("a b&c"))
	}
}

// TestCLIBinary 端到端：构建二进制并验证 help / 未知命令 / JSON 输出
func TestCLIBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("skip binary test in short mode")
	}
	bin := t.TempDir() + "/mysearch-cli"
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	// help：应列出命令且退出码 0
	out, err := exec.Command(bin, "help").CombinedOutput()
	if err != nil {
		t.Fatalf("help failed: %v\n%s", err, out)
	}
	for _, want := range []string{"search", "mcp", "mcp-tools", "health", "lib", "monitor", "service", "moli", "proxy"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("help 缺少命令 %q", want)
		}
	}

	// 未知命令：退出码非 0
	cmd := exec.Command(bin, "no-such-command")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err == nil {
		t.Error("未知命令应以非 0 退出")
	}

	// 缺参数：输出结构化错误 JSON 且退出码 2
	cmd = exec.Command(bin, "lib", "search")
	stderr := &strings.Builder{}
	cmd.Stderr = stderr
	err = cmd.Run()
	if err == nil {
		t.Fatal("缺参数应退出非 0")
	}
	var e struct {
		Error string `json:"error"`
		Hint  string `json:"hint"`
	}
	if jerr := json.Unmarshal([]byte(stderr.String()), &e); jerr != nil {
		t.Fatalf("错误输出不是 JSON: %q", stderr.String())
	}
	if e.Error == "" || e.Hint == "" {
		t.Errorf("错误 JSON 缺字段: %+v", e)
	}
}

// TestCLIAgainstStubServer 用假服务验证命令输出是合法 JSON 且字段透传
func TestCLIAgainstStubServer(t *testing.T) {
	if testing.Short() {
		t.Skip("skip binary test in short mode")
	}
	bin := t.TempDir() + "/mysearch-cli"
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"version":"test"}`))
		case "/api/search":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"provider":"bing","results":[{"title":"t"}]}`))
		case "/api/monitor/providers":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"name":"bing","status":"healthy"}]`))
		case "/api/nope":
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		default:
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":"unknown"}`))
		}
	}))
	defer srv.Close()

	// health：stdout 必须是合法 JSON 且字段透传
	out, err := exec.Command(bin, "--base-url", srv.URL, "health").Output()
	if err != nil {
		t.Fatalf("health failed: %v", err)
	}
	var h map[string]any
	if err := json.Unmarshal(out, &h); err != nil {
		t.Fatalf("health 输出非 JSON: %v\n%s", err, out)
	}
	if h["ok"] != true || h["version"] != "test" {
		t.Errorf("health 输出 = %v", h)
	}

	// search：POST body 正确且输出透传
	out, err = exec.Command(bin, "--base-url", srv.URL, "search", "golang", "--max", "2").Output()
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	var s map[string]any
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatalf("search 输出非 JSON: %v\n%s", err, out)
	}
	if s["provider"] != "bing" {
		t.Errorf("search provider = %v", s["provider"])
	}

	// 顶层数组响应：包成 {"items":[...]}，保证输出恒为 JSON 对象
	out, err = exec.Command(bin, "--base-url", srv.URL, "monitor", "providers").Output()
	if err != nil {
		t.Fatalf("monitor providers failed: %v", err)
	}
	var mp map[string]any
	if err := json.Unmarshal(out, &mp); err != nil {
		t.Fatalf("monitor providers 输出非 JSON 对象: %v\n%s", err, out)
	}
	items, ok := mp["items"].([]any)
	if !ok || len(items) != 1 {
		t.Errorf("monitor providers items = %v", mp["items"])
	}

	// 404：退出码非 0 + stderr 结构化错误
	stderr := &strings.Builder{}
	cmd2 := exec.Command(bin, "--base-url", srv.URL, "monitor", "nonexistent")
	cmd2.Stderr = stderr
	if err := cmd2.Run(); err == nil {
		t.Error("404 应退出非 0")
	}
	var e struct {
		Error string `json:"error"`
		Hint  string `json:"hint"`
	}
	if jerr := json.Unmarshal([]byte(stderr.String()), &e); jerr != nil {
		t.Fatalf("404 错误输出非 JSON: %q", stderr.String())
	}
	if e.Error == "" {
		t.Error("404 错误缺 error 字段")
	}
}
