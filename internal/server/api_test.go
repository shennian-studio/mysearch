package server

// API 集成测试：用 httptest 打真实 handler。
// 覆盖不依赖外网的路径：健康检查、配置读写校验、模板列表、搜索参数校验、管理端点。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mysearch/internal/config"
	"mysearch/internal/logx"
	"mysearch/internal/monitor"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.DefaultConfig()
	cfg.Templates["duckduckgo"] = &config.Template{
		Name: "duckduckgo", Type: "duckduckgo", Label: "DuckDuckGo",
		Kind: "scrape", NoAuth: true, Enabled: true,
	}
	cfg.Instances = []*config.Instance{{ID: "ddg-1", Template: "duckduckgo", Enabled: true}}
	cfg.Default = "duckduckgo"
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatalf("save cfg: %v", err)
	}
	mon := monitor.New(filepath.Join(dir, "counters.json"), 10, 20)
	gw := NewGateway(cfg, mon, nil)
	logger := logx.New(filepath.Join(dir, "logs"))
	s := New(cfg, gw, nil, logger)
	s.SetConfigPath(cfgPath)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, ts
}

// newEmptyServer 造一个没有任何启用实例的 server（搜索会立即失败，不触网）
func newEmptyServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	cfg := config.DefaultConfig()
	cfg.Templates["duckduckgo"] = &config.Template{
		Name: "duckduckgo", Type: "duckduckgo", Label: "DuckDuckGo",
		Kind: "scrape", NoAuth: true, Enabled: true,
	}
	// 实例存在但禁用 → 不会发起任何网络请求
	cfg.Instances = []*config.Instance{{ID: "ddg-1", Template: "duckduckgo", Enabled: false}}
	_ = cfg.Save(cfgPath)
	mon := monitor.New(filepath.Join(dir, "counters.json"), 10, 20)
	gw := NewGateway(cfg, mon, nil)
	logger := logx.New(filepath.Join(dir, "logs"))
	s := New(cfg, gw, nil, logger)
	s.SetConfigPath(cfgPath)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, ts
}

func getJSON(t *testing.T, ts *httptest.Server, path string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return resp.StatusCode, m
}

func TestHealthz(t *testing.T) {
	_, ts := newTestServer(t)
	code, body := getJSON(t, ts, "/healthz")
	if code != 200 {
		t.Fatalf("healthz status = %d (%v)", code, body)
	}
	if body["ok"] != true {
		t.Errorf("ok should be true: %v", body)
	}
	if _, ok := body["templates"]; !ok {
		t.Errorf("healthz should report templates: %v", body)
	}
	if _, ok := body["uptime_sec"]; !ok {
		t.Errorf("healthz should report uptime: %v", body)
	}
}

func TestTemplatesEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	code, body := getJSON(t, ts, "/api/templates")
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	tpls, _ := body["templates"].([]any)
	if len(tpls) == 0 {
		t.Error("templates should not be empty")
	}
}

func TestConfigGet(t *testing.T) {
	_, ts := newTestServer(t)
	code, body := getJSON(t, ts, "/api/config")
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	if body["port"] == nil {
		t.Errorf("config should include port: %v", body)
	}
	insts, _ := body["instances"].([]any)
	if len(insts) != 1 {
		t.Errorf("instances len = %d, want 1", len(insts))
	}
}

func TestConfigPostRejectsInvalid(t *testing.T) {
	_, ts := newTestServer(t)
	// 实例指向不存在的模板 → 400 + 错误明细
	payload := `{"port":8788,"templates":{},"instances":[{"id":"x-1","template":"ghost"}],"proxyPools":{},"memory":{},"log":{},"mihomoSync":{},"moli":{}}`
	resp, err := http.Post(ts.URL+"/api/config", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	if resp.StatusCode != 400 {
		t.Fatalf("invalid config should be rejected with 400, got %d (%v)", resp.StatusCode, m)
	}
	errs, _ := m["errors"].([]any)
	if len(errs) == 0 {
		t.Errorf("response should list errors: %v", m)
	}
}

func TestConfigPostAcceptsValid(t *testing.T) {
	s, ts := newTestServer(t)
	payload := `{"bind":"127.0.0.1","port":8788,"default":"duckduckgo","strategy":"round-robin","cooldownMs":30000,
	"templates":{"duckduckgo":{"name":"duckduckgo","type":"duckduckgo","kind":"scrape","noAuth":true,"enabled":true}},
	"instances":[{"id":"ddg-1","template":"duckduckgo","enabled":true}],
	"proxyPools":{},"memory":{"dbPath":"data/mysearch.db"},"log":{"dir":"data/logs","level":"info"},
	"mihomoSync":{"mode":"local"},"moli":{"mode":"cli","bin":"moli","waitMs":15000}}`
	resp, err := http.Post(ts.URL+"/api/config", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("valid config should be accepted, got %d", resp.StatusCode)
	}
	if s.cfg.Port != 8788 {
		t.Errorf("config should be applied in place: port=%d", s.cfg.Port)
	}
	// 落盘校验
	if _, err := os.Stat(s.cfgPath); err != nil {
		t.Errorf("config should be saved: %v", err)
	}
}

func TestSearchRequiresPost(t *testing.T) {
	_, ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/api/search")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 405 {
		t.Errorf("GET /api/search should be 405, got %d", resp.StatusCode)
	}
}

func TestSearchRejectsBadJSON(t *testing.T) {
	_, ts := newTestServer(t)
	resp, err := http.Post(ts.URL+"/api/search", "application/json", strings.NewReader("{not json"))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("bad json should be 400, got %d", resp.StatusCode)
	}
}

func TestSearchUnknownProviderReturnsError(t *testing.T) {
	_, ts := newEmptyServer(t)
	// provider 指向不存在的模板 → 在选模板阶段就失败，不会发起网络请求
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(ts.URL+"/api/search", "application/json",
		strings.NewReader(`{"query":"go","provider":"no-such-provider","max_results":3}`))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	var m map[string]any
	json.NewDecoder(resp.Body).Decode(&m)
	// 错误以 200 + {"error":...} 返回（前端按 body 展示）
	if m["error"] == nil {
		t.Errorf("unknown provider should return error field: %v", m)
	}
}

func TestMoliStatusEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	code, body := getJSON(t, ts, "/api/moli/status")
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	if _, ok := body["ok"]; !ok {
		t.Errorf("response should include ok: %v", body)
	}
}

func TestServiceStatusEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	code, body := getJSON(t, ts, "/api/service/status")
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	if body["pid"] == nil {
		t.Errorf("service status should include pid: %v", body)
	}
}

func TestSearxngInstancesEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	// 该端点会去拉 searx.space 注册表（境外，可能超时）——只验证结构，不等网络
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(ts.URL + "/api/searxng/instances")
	if err != nil {
		t.Skipf("registry fetch unavailable (network): %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	json.NewDecoder(resp.Body).Decode(&body)
	code := resp.StatusCode
	if code != 200 {
		t.Fatalf("status = %d", code)
	}
	if _, ok := body["instances"]; !ok {
		t.Errorf("response should include instances: %v", body)
	}
	modes, _ := body["modes"].([]any)
	if len(modes) == 0 {
		t.Errorf("response should describe available modes: %v", body)
	}
}

func TestSearxngTestRequiresPost(t *testing.T) {
	_, ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/api/searxng/test")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 405 {
		t.Errorf("GET should be 405, got %d", resp.StatusCode)
	}
}

func TestSearxngTestRejectsMissingURL(t *testing.T) {
	_, ts := newTestServer(t)
	resp, err := http.Post(ts.URL+"/api/searxng/test", "application/json", strings.NewReader(`{"mode":"direct"}`))
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Errorf("missing url should be 400, got %d", resp.StatusCode)
	}
}

func TestLogsEndpoint(t *testing.T) {
	_, ts := newTestServer(t)
	resp, err := http.Get(ts.URL + "/api/logs")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("logs status = %d", resp.StatusCode)
	}
}

// TestMain 给整个包设 20 秒上限：任何测试触网卡住时快速失败，而不是拖慢 CI
func TestMain(m *testing.M) {
	done := make(chan int, 1)
	go func() { done <- m.Run() }()
	select {
	case code := <-done:
		os.Exit(code)
	case <-time.After(20 * time.Second):
		fmt.Fprintln(os.Stderr, "server package tests timed out (20s)")
		os.Exit(1)
	}
}

// 部分字段回传：优先保留原值。POST 只带 cooldownMs，其余字段必须原样保留。
func TestConfigPostPreservesMissingFields(t *testing.T) {
	s, ts := newTestServer(t)
	_, before := getJSON(t, ts, "/api/config")

	// 只改 cooldownMs，不带 search/cacheFill/moli/aggregateTimeoutMs
	payload := map[string]any{"cooldownMs": 50000}
	b, _ := json.Marshal(payload)
	resp, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	resp.Body.Close()

	_, after := getJSON(t, ts, "/api/config")
	if after["cooldownMs"] != float64(50000) {
		t.Errorf("cooldownMs 未生效: %v", after["cooldownMs"])
	}
	for _, k := range []string{"search", "cacheFill", "moli", "aggregateTimeoutMs"} {
		if before[k] == nil {
			continue
		}
		bs, _ := json.Marshal(before[k])
		as, _ := json.Marshal(after[k])
		if string(bs) != string(as) {
			t.Errorf("%s 被清空/改变:\n before=%s\n after =%s", k, bs, as)
		}
	}
	// 运行内存也同步（Apply 已生效）
	if s.cfg.CooldownMs != 50000 {
		t.Errorf("内存 cooldownMs=%d", s.cfg.CooldownMs)
	}
}

// search 内部部分回传：只改 retryCount，其余 search 子字段保留。
func TestConfigPostPartialSearchMerge(t *testing.T) {
	s, ts := newTestServer(t)
	_, before := getJSON(t, ts, "/api/config")
	bs, _ := json.Marshal(before["search"])

	payload := map[string]any{"search": map[string]any{"retryCount": 3}}
	b, _ := json.Marshal(payload)
	resp, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	resp.Body.Close()

	_, after := getJSON(t, ts, "/api/config")
	as, _ := json.Marshal(after["search"])
	if !bytes.Contains(as, []byte(`"retryCount":3`)) {
		t.Errorf("retryCount 未生效: %s", as)
	}
	// decayTauDays 等其余 search 字段应保留（原值非 0，未被冲成 0）
	var searchAfter map[string]any
	_ = json.Unmarshal(as, &searchAfter)
	if searchAfter["decayTauDays"] == nil || searchAfter["decayTauDays"] == float64(0) {
		t.Errorf("search.decayTauDays 被清空: %v", searchAfter["decayTauDays"])
	}
	if string(bs) == string(as) {
		t.Errorf("search 完全未变，说明合并未生效")
	}
	if s.cfg.Search.RetryCount != 3 {
		t.Errorf("内存 retryCount=%d", s.cfg.Search.RetryCount)
	}
}

// settings 部分回传同样保留原值。
func TestSettingsPostPreservesMissing(t *testing.T) {
	s, ts := newTestServer(t)
	_, before := getJSON(t, ts, "/api/settings")

	payload := map[string]any{"cooldownMs": 77777}
	b, _ := json.Marshal(payload)
	resp, err := http.Post(ts.URL+"/api/settings", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	resp.Body.Close()

	_, after := getJSON(t, ts, "/api/settings")
	if after["cooldownMs"] != float64(77777) {
		t.Errorf("cooldownMs 未生效: %v", after["cooldownMs"])
	}
	bs, _ := json.Marshal(before["search"])
	as, _ := json.Marshal(after["search"])
	if string(bs) != string(as) {
		t.Errorf("settings 保存后 search 被改变:\n before=%s\n after =%s", bs, as)
	}
	if s.cfg.CooldownMs != 77777 {
		t.Errorf("内存 cooldownMs=%d", s.cfg.CooldownMs)
	}
}

// boolPtr 测试辅助：Template.Enabled 是 *bool
func boolPtr(b bool) *bool { return &b }
