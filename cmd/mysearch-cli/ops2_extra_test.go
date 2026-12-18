package main

// service / moli / monitor / logs / config / templates / proxy / search Run 补测。

import (
	"net/http"
	"testing"
)

func TestServiceRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	for _, sub := range []string{"reload", "restart", "status"} {
		if got := runCmd(t, "service", []string{sub}); got == nil {
			t.Errorf("service %s 应 emit", sub)
		}
	}
}

func TestMoliRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/moli/status", "/api/searxng/instances":
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/api/moli/control", "/api/moli/enforce", "/api/searxng/test":
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	})
	defer srv.Close()
	stubBase = srv.URL

	for _, sub := range []string{"status", "start", "stop", "restart", "enforce", "instances"} {
		if got := runCmd(t, "moli", []string{sub}); got == nil {
			t.Errorf("moli %s 应 emit", sub)
		}
	}
	// test 子命令（--url）
	if got := runCmd(t, "moli", []string{"test", "--url", "http://x", "--mode", "direct"}); got == nil {
		t.Error("moli test 应 emit")
	}
}

func TestMonitorRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	for _, sub := range []string{"overview", "providers", "blocks", "lib", "memory", "processes"} {
		if got := runCmd(t, "monitor", []string{sub}); got == nil {
			t.Errorf("monitor %s 应 emit", sub)
		}
	}
}

func TestLogsRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"lines":[]}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	if got := runCmd(t, "logs", []string{"--tail", "10", "--file", "search"}); got == nil {
		t.Fatal("logs 应 emit")
	}
}

func TestConfigRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"templates":{}}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	if got := runCmd(t, "config", nil); got == nil {
		t.Fatal("config 应 emit")
	}
	if got := runCmd(t, "config", []string{"snapshot"}); got == nil {
		t.Fatal("config snapshot 应 emit")
	}
}

func TestTemplatesRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"templates":[]}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	if got := runCmd(t, "templates", nil); got == nil {
		t.Fatal("templates 应 emit")
	}
}

func TestProxyRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	// preview/import 用 path 分支（无 file）
	if got := runCmd(t, "proxy", []string{"preview", "--path", "/etc/mihomo/config.yaml"}); got == nil {
		t.Error("proxy preview 应 emit")
	}
	if got := runCmd(t, "proxy", []string{"test", "--url", "http://127.0.0.1:7890"}); got == nil {
		t.Error("proxy test 应 emit")
	}
}

func TestSearchRun(t *testing.T) {
	srv := httptestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[]}`))
	})
	defer srv.Close()
	stubBase = srv.URL

	if got := runCmd(t, "search", []string{"go", "--provider", "baidu", "--max", "5", "--fresh"}); got == nil {
		t.Fatal("search 应 emit")
	}
}
