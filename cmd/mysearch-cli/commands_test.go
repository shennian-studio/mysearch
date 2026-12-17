package main

// CLI 内部逻辑测试：命令注册与查找、错误退出路径、帮助输出、工具函数。

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// httptestServer 起一个本地测试服务
func httptestServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	return httptest.NewServer(h)
}

func TestAllCommandsRegistered(t *testing.T) {
	// 每个命令都应有 Name/Short/Usage，且名字唯一
	seen := map[string]bool{}
	for _, c := range commands {
		if c.Name == "" {
			t.Error("存在空名字的命令")
		}
		if seen[c.Name] {
			t.Errorf("命令名重复: %q", c.Name)
		}
		seen[c.Name] = true
		if c.Short == "" {
			t.Errorf("命令 %q 缺 Short 描述", c.Name)
		}
		if c.Usage == "" {
			t.Errorf("命令 %q 缺 Usage 说明", c.Name)
		}
		if c.Run == nil {
			t.Errorf("命令 %q 没有 Run 实现", c.Name)
		}
	}
}

func TestFindCommandByNameAndAlias(t *testing.T) {
	c := findCommand("search")
	if c == nil {
		t.Fatal("应能找到 search 命令")
	}
	if findCommand("no-such-command") != nil {
		t.Error("不存在的命令应返回 nil")
	}
}

func TestExitErrorMessage(t *testing.T) {
	e := &exitError{Code: 2, Err: "缺少查询词", Hint: "用法: xxx"}
	if e.Error() != "缺少查询词" {
		t.Errorf("Error() = %q", e.Error())
	}
}

func TestHelperFunctions(t *testing.T) {
	if itoa(42) != "42" {
		t.Errorf("itoa = %q", itoa(42))
	}
	if got := queryEscape("a b&c=d"); !strings.Contains(got, "%26") || !strings.Contains(got, "+") {
		t.Errorf("queryEscape = %q", got)
	}
	var v map[string]any
	if err := jsonUnmarshal([]byte(`{"a":1}`), &v); err != nil {
		t.Errorf("jsonUnmarshal 失败: %v", err)
	}
	if v["a"] != float64(1) {
		t.Errorf("jsonUnmarshal 结果异常: %v", v)
	}
	if err := jsonUnmarshal([]byte(`{bad`), &v); err == nil {
		t.Error("非法 JSON 应报错")
	}
}

func TestJoinQuery(t *testing.T) {
	if got := joinQuery([]string{"a=1", "b=2"}); got != "a=1&b=2" {
		t.Errorf("joinQuery = %q", got)
	}
	if got := joinQuery(nil); got != "" {
		t.Errorf("joinQuery(nil) = %q, want 空", got)
	}
}

func TestBoolFlagKeys(t *testing.T) {
	// 布尔 flag 不消费后续位置参数
	fs := parseFlags([]string{"--fresh", "query"})
	if !fs.boolVal("fresh") {
		t.Error("--fresh 应为 true")
	}
	if len(fs.rest) != 1 || fs.rest[0] != "query" {
		t.Errorf("位置参数应保留: %v", fs.rest)
	}
	// 非布尔 flag 消费下一个值
	fs2 := parseFlags([]string{"--max", "5", "query"})
	if fs2.intVal("max", 0) != 5 {
		t.Errorf("--max 应为 5，实际 %d", fs2.intVal("max", 0))
	}
	if len(fs2.rest) != 1 {
		t.Errorf("位置参数应保留: %v", fs2.rest)
	}
}

func TestHelpListsAllCommands(t *testing.T) {
	bin := t.TempDir() + "/mysearch-cli"
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "help").CombinedOutput()
	if err != nil {
		t.Fatalf("help 失败: %v\n%s", err, out)
	}
	for _, c := range commands {
		if !strings.Contains(string(out), c.Name) {
			t.Errorf("help 未列出命令 %q", c.Name)
		}
	}
}

func TestCommandHelpDetail(t *testing.T) {
	bin := t.TempDir() + "/mysearch-cli"
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "help", "search").CombinedOutput()
	if err != nil {
		t.Fatalf("help search 失败: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "search") {
		t.Errorf("应包含命令名，实际 %q", string(out))
	}
	// 未知命令的 help 应以非 0 退出
	cmd := exec.Command(bin, "help", "no-such-cmd")
	if err := cmd.Run(); err == nil {
		t.Error("未知命令的 help 应以非 0 退出")
	}
}

func TestVersionCommand(t *testing.T) {
	bin := t.TempDir() + "/mysearch-cli"
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("version 失败: %v", err)
	}
	if !strings.Contains(string(out), "mysearch-cli") {
		t.Errorf("version 输出异常: %q", string(out))
	}
}

func TestClientDoBuildsRequest(t *testing.T) {
	// client.do 应正确拼接 URL、设置 Authorization、解析 JSON
	var gotPath, gotAuth string
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	defer srv.Close()

	c := &client{baseURL: srv.URL, token: "tok", timeout: 5, http: srv.Client()}
	res, err := c.do("POST", "/api/status", map[string]any{"x": 1})
	if err != nil {
		t.Fatalf("do 失败: %v", err)
	}
	if gotPath != "/api/status" {
		t.Errorf("路径 = %q", gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if res["ok"] != true {
		t.Errorf("响应解析异常: %v", res)
	}
}

func TestClientDoReportsHTTPError(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	})
	defer srv.Close()
	c := &client{baseURL: srv.URL, timeout: 5, http: srv.Client()}
	_, err := c.do("GET", "/api/nope", nil)
	if err == nil {
		t.Fatal("404 应返回错误")
	}
	ae, ok := err.(*apiError)
	if !ok {
		t.Fatalf("错误类型 = %T", err)
	}
	if ae.Status != 404 || ae.Msg != "not found" {
		t.Errorf("apiError = %+v", ae)
	}
}

func TestClientUnreachable(t *testing.T) {
	c := &client{baseURL: "http://127.0.0.1:1", timeout: 2}
	_, err := c.do("GET", "/healthz", nil)
	if err == nil {
		t.Error("服务不可达应返回错误")
	}
	if !strings.Contains(err.Error(), "运行") {
		t.Errorf("错误信息应提示服务是否在运行，实际 %q", err.Error())
	}
}

func TestEmitOutputsJSON(t *testing.T) {
	g := &global{}
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	emit(g, map[string]any{"a": 1})
	w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	buf.ReadFrom(r)
	var v map[string]any
	if err := json.Unmarshal(buf.Bytes(), &v); err != nil {
		t.Fatalf("emit 输出非 JSON: %v\n%s", err, buf.String())
	}
	if v["a"] != float64(1) {
		t.Errorf("emit 输出 = %v", v)
	}
}
