package main

// apiFail / commands_ops init 补测：注入 emitErrFn 捕获，stub server 覆盖 health Run。

import (
	"errors"
	"net/http"
	"testing"
)

func TestAPIFailHints(t *testing.T) {
	old := emitErrFn
	t.Cleanup(func() { emitErrFn = old })
	var gotCode int
	var gotMsg, gotHint string
	emitErrFn = func(code int, msg, hint string) {
		gotCode, gotMsg, gotHint = code, msg, hint
	}

	// 404 → hint 端点
	apiFail(&apiError{Status: 404, Msg: "nf"})
	if gotCode != 1 || gotMsg != "nf" || gotHint == "" {
		t.Errorf("404 应带 hint: %d %q %q", gotCode, gotMsg, gotHint)
	}
	// 405 → hint 方法
	apiFail(&apiError{Status: 405, Msg: "method"})
	if gotHint == "" || gotHint == gotHint[:0] {
		// 405 应有 hint（确认端点要求特定方法）
		if gotHint == "" {
			t.Error("405 应带 hint")
		}
	}
	// 500 → hint 日志
	apiFail(&apiError{Status: 500, Msg: "srv"})
	if gotHint == "" {
		t.Error("500 应带 hint")
	}
	// 普通错误 → 无 hint
	apiFail(errors.New("plain"))
	if gotHint != "" {
		t.Errorf("普通错误不应有 hint: %q", gotHint)
	}
}

func TestAPIFailNoMatch(t *testing.T) {
	old := emitErrFn
	t.Cleanup(func() { emitErrFn = old })
	var gotCode, gotHint string
	emitErrFn = func(code int, msg, hint string) {
		gotCode, gotHint = "", hint
	}
	_ = gotCode
	// 200（非错误状态）→ 无 hint
	apiFail(&apiError{Status: 200, Msg: "ok"})
	if gotHint != "" {
		t.Errorf("200 不应有 hint: %q", gotHint)
	}
}

func TestHealthRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/api/status":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true,"version":"dev"}`))
		default:
			http.NotFound(w, r)
		}
	})
	defer srv.Close()

	old := emitFn
	t.Cleanup(func() { emitFn = old })
	var emitted any
	emitFn = func(g *global, v any) { emitted = v }

	g := &global{baseURL: srv.URL, timeout: 5}
	for _, c := range commands {
		if c.Name == "health" {
			c.Run(g, nil)
			break
		}
	}
	if emitted == nil {
		t.Fatal("health 应 emit 结果")
	}
	if m, ok := emitted.(map[string]any); !ok || m["alive"] != true || m["auth_ok"] != true {
		t.Errorf("health 输出异常: %+v", emitted)
	}
}

func TestStatusRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"pid":1,"version":"dev"}`))
	})
	defer srv.Close()

	old := emitFn
	t.Cleanup(func() { emitFn = old })
	var emitted any
	emitFn = func(g *global, v any) { emitted = v }

	g := &global{baseURL: srv.URL, timeout: 5}
	for _, c := range commands {
		if c.Name == "status" {
			c.Run(g, nil)
			break
		}
	}
	if m, ok := emitted.(map[string]any); !ok || m["pid"] != float64(1) {
		t.Errorf("status 输出异常: %+v", emitted)
	}
}
