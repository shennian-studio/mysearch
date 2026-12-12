package server

// mihomo 代理池导入链路测试：预览 → 导入建池 → 参数校验。
// 不触网：用 content 直接喂 YAML。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func postJSON(t *testing.T, ts *httptest.Server, path, body string) map[string]any {
	t.Helper()
	resp, err := http.Post(ts.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return m
}

const listenerYAML = `listeners:
  - name: "EXIT_10000"
    type: http
    port: 10000
    proxy: "香港01"
  - name: "EXIT_10020"
    type: http
    port: 10020
    proxy: "日本01"
`

func TestMihomoPreviewFromContent(t *testing.T) {
	_, ts := newTestServer(t)
	body, _ := json.Marshal(map[string]any{"content": listenerYAML})
	res := postJSON(t, ts, "/api/proxy/mihomo/preview", string(body))
	if res["ok"] != true {
		t.Fatalf("preview failed: %v", res)
	}
	list, _ := res["listeners"].([]any)
	if len(list) != 2 {
		t.Fatalf("want 2 listeners, got %d", len(list))
	}
	if res["source"] != "content" {
		t.Errorf("source = %v", res["source"])
	}
}

func TestMihomoPreviewNoListeners(t *testing.T) {
	_, ts := newTestServer(t)
	body, _ := json.Marshal(map[string]any{"content": "mixed-port: 7890\n"})
	res := postJSON(t, ts, "/api/proxy/mihomo/preview", string(body))
	if res["ok"] != false {
		t.Fatalf("should report no listeners: %v", res)
	}
	if !strings.Contains(res["error"].(string), "listeners") {
		t.Errorf("error should mention listeners: %v", res["error"])
	}
}

func TestMihomoImportCreatesPools(t *testing.T) {
	s, ts := newTestServer(t)
	body, _ := json.Marshal(map[string]any{
		"content": listenerYAML, "host": "127.0.0.1", "prefix": "jp-",
	})
	res := postJSON(t, ts, "/api/proxy/mihomo/import", string(body))
	if res["ok"] != true {
		t.Fatalf("import failed: %v", res)
	}
	if len(s.cfg.ProxyPools) != 2 {
		t.Fatalf("want 2 pools, got %d: %+v", len(s.cfg.ProxyPools), s.cfg.ProxyPools)
	}
	for name, p := range s.cfg.ProxyPools {
		if !strings.HasPrefix(name, "jp-") {
			t.Errorf("pool name should carry prefix: %q", name)
		}
		if p.ProxyURL == "" {
			t.Errorf("pool %q should have proxyUrl", name)
		}
		if !p.IsActive {
			t.Errorf("pool %q should be active", name)
		}
	}
}

func TestMihomoImportRejectsBadHost(t *testing.T) {
	s, ts := newTestServer(t)
	body, _ := json.Marshal(map[string]any{"content": listenerYAML, "host": "bad host/../x"})
	res := postJSON(t, ts, "/api/proxy/mihomo/import", string(body))
	if res["ok"] != false {
		t.Fatalf("bad host should be rejected: %v", res)
	}
	if len(s.cfg.ProxyPools) != 0 {
		t.Error("no pools should be created on rejection")
	}
}

func TestMihomoImportRecordsSyncSource(t *testing.T) {
	s, ts := newTestServer(t)
	body, _ := json.Marshal(map[string]any{
		"content": listenerYAML, "host": "10.0.0.1", "prefix": "m-",
	})
	res := postJSON(t, ts, "/api/proxy/mihomo/import", string(body))
	if res["ok"] != true {
		t.Fatalf("import failed: %v", res)
	}
	if s.cfg.MihomoSync.Host != "10.0.0.1" {
		t.Errorf("sync host should be remembered, got %q", s.cfg.MihomoSync.Host)
	}
	if s.cfg.MihomoSync.Mode != "file" {
		t.Errorf("sync mode should be file when content given, got %q", s.cfg.MihomoSync.Mode)
	}
	// content 本身可能含密钥，不应存进配置
	if s.cfg.MihomoSync.Path != "" {
		t.Logf("sync path = %q (content 不入库)", s.cfg.MihomoSync.Path)
	}
}

func TestMihomoImportFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(listenerYAML), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	s, ts := newTestServer(t)
	body, _ := json.Marshal(map[string]any{"path": path})
	res := postJSON(t, ts, "/api/proxy/mihomo/import", string(body))
	if res["ok"] != true {
		t.Fatalf("import from file failed: %v", res)
	}
	if len(s.cfg.ProxyPools) != 2 {
		t.Errorf("want 2 pools, got %d", len(s.cfg.ProxyPools))
	}
}

func TestMihomoImportMissingFile(t *testing.T) {
	_, ts := newTestServer(t)
	body, _ := json.Marshal(map[string]any{"path": "/nonexistent/mihomo.yaml"})
	res := postJSON(t, ts, "/api/proxy/mihomo/import", string(body))
	if res["ok"] != false {
		t.Fatalf("missing file should fail gracefully: %v", res)
	}
}
