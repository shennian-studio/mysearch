package main

// lib / knowledge / fetch Run 补测：stub server + emitFn 捕获。

import (
	"net/http"
	"testing"
)

func runCmd(t *testing.T, name string, args []string) any {
	t.Helper()
	old := emitFn
	t.Cleanup(func() { emitFn = old })
	var emitted any
	emitFn = func(g *global, v any) { emitted = v }
	for _, c := range commands {
		if c.Name == name {
			c.Run(&global{baseURL: stubBase, timeout: 5}, args)
			return emitted
		}
	}
	t.Fatalf("命令 %q 不存在", name)
	return nil
}

// stubBase 由 TestLibRun 等动态设置；用全局避免传参复杂度。
var stubBase string

func TestLibRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/lib":
			_, _ = w.Write([]byte(`{"items":[]}`))
		case "GET /api/monitor/lib":
			_, _ = w.Write([]byte(`{"hits":1,"misses":0}`))
		case "POST /api/lib/dedup":
			_, _ = w.Write([]byte(`{"deleted":0}`))
		case "DELETE /api/lib":
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case "POST /api/lib/import-items":
			_, _ = w.Write([]byte(`{"imported":0}`))
		case "GET /api/lib/index-stats":
			_, _ = w.Write([]byte(`{"doc_count":0}`))
		case "GET /api/lib/journal-mode":
			_, _ = w.Write([]byte(`{"mode":"wal"}`))
		default:
			http.NotFound(w, r)
		}
	})
	defer srv.Close()
	stubBase = srv.URL

	cases := []struct {
		args []string
	}{
		{[]string{"search", "go"}},
		{[]string{"stats"}},
		{[]string{"dedup"}},
		{[]string{"delete", "--hash", "abc"}},
		{[]string{"index-stats"}},
		{[]string{"journal-mode"}},
	}
	for _, c := range cases {
		if got := runCmd(t, "lib", c.args); got == nil {
			t.Errorf("lib %v 应 emit，got nil", c.args)
		}
	}
}

func TestKnowledgeRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[]}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	if got := runCmd(t, "knowledge", []string{"go"}); got == nil {
		t.Fatal("knowledge 应 emit")
	}
}

func TestFetchRunTruncate(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"url":"u","text":"1234567890"}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	got := runCmd(t, "fetch", []string{"https://a.com", "--chars", "3"})
	if got == nil {
		t.Fatal("fetch 应 emit")
	}
	m := got.(map[string]any)
	if m["text"] != "123" {
		t.Errorf("截断应得 123, got %v", m["text"])
	}
	if m["truncated"] != true {
		t.Error("应标记 truncated")
	}
}

func TestFetchRunNoTruncate(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"url":"u","text":"hi"}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	got := runCmd(t, "fetch", []string{"https://a.com"})
	m := got.(map[string]any)
	if m["text"] != "hi" || m["truncated"] != nil {
		t.Errorf("不应截断: %+v", m)
	}
}
