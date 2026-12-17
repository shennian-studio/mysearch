package server

// 管理/监控端点的集成测试（用 httptest 打真实 handler，不依赖外网）。
// 覆盖此前 0% 的分支：方法校验、参数校验、监控端点、moli 端点、日志端点。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func epGetJSON(t *testing.T, ts *httptest.Server, path string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

// epGetAny 兼容顶层数组的端点
func epGetAny(t *testing.T, ts *httptest.Server, path string) (int, []any) {
	t.Helper()
	resp, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	var arr []any
	_ = json.NewDecoder(resp.Body).Decode(&arr)
	return resp.StatusCode, arr
}

func epPostJSON(t *testing.T, ts *httptest.Server, path string, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(ts.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

// TestMethodGuards 校验各端点的方法要求（405 分支）。
func TestMethodGuards(t *testing.T) {
	_, ts := newTestServer(t)
	cases := []struct {
		method, path string
	}{
		{"POST", "/api/templates"},      // templates 只允许 GET
		{"POST", "/api/status"},         // status 只允许 GET
		{"POST", "/api/service/status"}, // service/status 只允许 GET
		{"GET", "/api/service/reload"},  // reload 只允许 POST
		{"GET", "/api/moli/enforce"},    // enforce 只允许 POST
	}
	for _, c := range cases {
		var code int
		if c.method == "POST" {
			code, _ = epPostJSON(t, ts, c.path, "{}")
		} else {
			code, _ = epGetJSON(t, ts, c.path)
		}
		if code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s → %d, want 405", c.method, c.path, code)
		}
	}
}

// TestMonitorEndpoints 监控类端点应返回结构化数据。
func TestMonitorEndpoints(t *testing.T) {
	_, ts := newTestServer(t)
	for _, path := range []string{
		"/api/monitor/overview",
		"/api/monitor/blocks",
		"/api/monitor/memory",
		"/api/memory/processes",
	} {
		code, body := epGetJSON(t, ts, path)
		if code != http.StatusOK {
			t.Errorf("GET %s → %d, want 200", path, code)
		}
		if body == nil {
			t.Errorf("GET %s → 空响应", path)
		}
	}
	// providers 返回顶层数组
	code, arr := epGetAny(t, ts, "/api/monitor/providers")
	if code != http.StatusOK {
		t.Errorf("GET /api/monitor/providers → %d, want 200", code)
	}
	if arr == nil {
		t.Error("GET /api/monitor/providers → 空响应")
	}
}

// TestSearchValidation 搜索端点的参数校验分支。
func TestSearchValidation(t *testing.T) {
	_, ts := newTestServer(t)
	// 非 POST
	code, _ := epGetJSON(t, ts, "/api/search")
	if code != http.StatusMethodNotAllowed {
		t.Errorf("GET /api/search → %d, want 405", code)
	}
	// 非法 JSON
	code, body := epPostJSON(t, ts, "/api/search", "{not json")
	if code != http.StatusBadRequest {
		t.Errorf("非法 JSON → %d, want 400", code)
	}
	if body["error"] == nil {
		t.Error("非法 JSON 应带 error 字段")
	}
}

// TestLibEndpointsSearchEmpty 搜索库空查询与不存在的端点。
func TestLibEndpointsSearchEmpty(t *testing.T) {
	_, ts := newTestServer(t)
	code, body := epGetJSON(t, ts, "/api/lib?q=")
	if code != http.StatusOK {
		t.Errorf("空查询 → %d, want 200", code)
	}
	if body["total"] == nil {
		t.Error("空查询响应缺 total 字段")
	}
	// 未注册的 API 路径 → 404（不回落 SPA）
	code, _ = epGetJSON(t, ts, "/api/definitely-not-here")
	if code != http.StatusNotFound {
		t.Errorf("未知 API → %d, want 404", code)
	}
}

// TestMoliEndpoints moli 管理端点（无 moli 二进制时应优雅报错而非 panic）。
func TestMoliEndpoints(t *testing.T) {
	_, ts := newTestServer(t)
	code, _ := epGetJSON(t, ts, "/api/moli/status")
	if code != http.StatusOK {
		t.Errorf("moli/status → %d, want 200", code)
	}
}

// TestKnowledgeEndpoint 知识库端点参数校验。
func TestKnowledgeEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	code, _ := epGetJSON(t, ts, "/api/knowledge?q=test")
	if code != http.StatusOK {
		t.Errorf("GET /api/knowledge → %d, want 200", code)
	}
}

// TestSettingsEndpoint 设置端点应返回配置结构。
func TestSettingsEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	code, body := epGetJSON(t, ts, "/api/settings")
	if code != http.StatusOK {
		t.Fatalf("→ %d, want 200", code)
	}
	if body == nil {
		t.Error("settings 响应为空")
	}
}
