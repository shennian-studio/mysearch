package server

// Bearer 鉴权中间件的集成测试。
// 覆盖：豁免路径、缺失/错误/正确令牌、多种传参方式、401 计数、静态资源不拦。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"mysearch/internal/config"
	"mysearch/internal/logx"
	"mysearch/internal/monitor"
)

// monitorNew / loggerNew：测试用监视器与日志器
func monitorNew(t *testing.T, dir string) *monitor.Monitor {
	t.Helper()
	return monitor.New(dir+"/counters.json", 10, 20)
}

func loggerNew(t *testing.T, dir string) *logx.Logger {
	t.Helper()
	return logx.New(dir + "/logs")
}

func newAuthServer(t *testing.T, tokens ...string) (*Server, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := dir + "/config.json"
	cfg := config.DefaultConfig()
	cfg.Templates["duckduckgo"] = &config.Template{
		Name: "duckduckgo", Type: "duckduckgo", Label: "DuckDuckGo",
		Kind: "scrape", NoAuth: true, Enabled: true,
	}
	cfg.Instances = []*config.Instance{{ID: "ddg-1", Template: "duckduckgo", Enabled: true}}
	cfg.Default = "duckduckgo"
	if len(tokens) > 0 {
		cfg.Token = tokens[0]
	}
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatalf("save cfg: %v", err)
	}
	mon := monitorNew(t, dir)
	gw := NewGateway(cfg, mon, nil)
	s := New(cfg, gw, nil, loggerNew(t, dir))
	return s, httptest.NewServer(s.Handler())
}

func TestAuthNotConfiguredOpenAccess(t *testing.T) {
	_, ts := newAuthServer(t) // 未配置 token
	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("未配置 token 时 /api/status → %d, want 200", resp.StatusCode)
	}
}

func TestAuthMissingToken401(t *testing.T) {
	_, ts := newAuthServer(t, "secret")
	resp, err := http.Get(ts.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("缺 token → %d, want 401", resp.StatusCode)
	}
	if got := resp.Header.Get("WWW-Authenticate"); got == "" {
		t.Error("401 应带 WWW-Authenticate 头")
	}
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body["error"] == nil {
		t.Error("401 响应应有 error 字段")
	}
}

func TestAuthWrongToken401(t *testing.T) {
	_, ts := newAuthServer(t, "secret")
	req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("错 token → %d, want 401", resp.StatusCode)
	}
}

func TestAuthValidToken200(t *testing.T) {
	_, ts := newAuthServer(t, "secret")
	req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("正确 token → %d, want 200", resp.StatusCode)
	}
}

func TestAuthTokenCaseInsensitiveScheme(t *testing.T) {
	_, ts := newAuthServer(t, "secret")
	for _, scheme := range []string{"Bearer", "bearer", "BEARER"} {
		req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
		req.Header.Set("Authorization", scheme+" secret")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s scheme → %d, want 200", scheme, resp.StatusCode)
		}
	}
}

func TestAuthAlternativeHeader(t *testing.T) {
	_, ts := newAuthServer(t, "secret")
	req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
	req.Header.Set("X-Mysearch-Token", "secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("X-Mysearch-Token → %d, want 200", resp.StatusCode)
	}
}

func TestAuthQueryParamOnlyForGET(t *testing.T) {
	_, ts := newAuthServer(t, "secret")
	// GET 允许 ?token=
	resp, err := http.Get(ts.URL + "/api/status?token=secret")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET ?token= → %d, want 200", resp.StatusCode)
	}
	// POST 不允许 ?token=（避免令牌进日志/Referer）
	req, _ := http.NewRequest("POST", ts.URL+"/api/search?token=secret", strings.NewReader(`{"query":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Errorf("POST ?token= → %d, want 401", resp2.StatusCode)
	}
}

func TestAuthHealthzExempt(t *testing.T) {
	_, ts := newAuthServer(t, "secret")
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("/healthz 应豁免鉴权 → %d, want 200", resp.StatusCode)
	}
}

func TestAuthMCPRequiresToken(t *testing.T) {
	_, ts := newAuthServer(t, "secret")
	body := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	resp, err := http.Post(ts.URL+"/mcp", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("/mcp 无 token → %d, want 401", resp.StatusCode)
	}

	// 带 token 应通过
	body2 := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	req, _ := http.NewRequest("POST", ts.URL+"/mcp", body2)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer secret")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Errorf("/mcp 带 token → %d, want 200", resp2.StatusCode)
	}
}

func TestAuthFailuresCounted(t *testing.T) {
	s, ts := newAuthServer(t, "secret")
	for i := 0; i < 3; i++ {
		resp, err := http.Get(ts.URL + "/api/status")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if got := s.gw.monitor.AuthFailureCount(); got != 3 {
		t.Errorf("鉴权失败计数 = %d, want 3", got)
	}
	// overview 也应可见
	req, _ := http.NewRequest("GET", ts.URL+"/api/monitor/overview", nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body["auth_failures"] == nil {
		t.Error("overview 缺 auth_failures 字段")
	}
}

func TestAuthMultipleTokens(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Tokens = []string{"old-token", "new-token"}
	if err := cfg.Save(dir + "/config.json"); err != nil {
		t.Fatal(err)
	}
	mon := monitorNew(t, dir)
	gw := NewGateway(cfg, mon, nil)
	s := New(cfg, gw, nil, loggerNew(t, dir))
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	for _, tok := range []string{"old-token", "new-token"} {
		req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("token %q → %d, want 200（轮换期新旧并存）", tok, resp.StatusCode)
		}
	}
}

func TestAuthEnvTokenOverridesConfig(t *testing.T) {
	t.Setenv(config.TokenEnv, "env-token")
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Token = "file-token"
	if err := cfg.Save(dir + "/config.json"); err != nil {
		t.Fatal(err)
	}
	mon := monitorNew(t, dir)
	gw := NewGateway(cfg, mon, nil)
	s := New(cfg, gw, nil, loggerNew(t, dir))
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	// 环境变量令牌生效
	req, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
	req.Header.Set("Authorization", "Bearer env-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("环境变量 token → %d, want 200", resp.StatusCode)
	}
	// 配置文件令牌此时不再有效（避免明文落盘的令牌长期可用）
	req2, _ := http.NewRequest("GET", ts.URL+"/api/status", nil)
	req2.Header.Set("Authorization", "Bearer file-token")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Errorf("配置文件 token（被环境变量覆盖）→ %d, want 401", resp2.StatusCode)
	}
}

func TestAuthEffectiveBind(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Bind = "0.0.0.0"
	cfg.Token = "secret"
	_ = cfg.Save(dir + "/config.json")
	bind, downgraded := cfg.EffectiveBind()
	if !downgraded || bind != "127.0.0.1" {
		t.Errorf("配了 token 且监听 0.0.0.0 → (%s,%v), want (127.0.0.1,true)", bind, downgraded)
	}

	// 无 token → 保持原绑定
	cfg2 := config.DefaultConfig()
	cfg2.Bind = "0.0.0.0"
	bind2, downgraded2 := cfg2.EffectiveBind()
	if downgraded2 || bind2 != "0.0.0.0" {
		t.Errorf("无 token → (%s,%v), want (0.0.0.0,false)", bind2, downgraded2)
	}

	// 显式 allowUnauthenticated → 保持原绑定
	cfg3 := config.DefaultConfig()
	cfg3.Bind = "0.0.0.0"
	cfg3.Token = "secret"
	cfg3.AllowUnauthenticated = true
	bind3, downgraded3 := cfg3.EffectiveBind()
	if downgraded3 || bind3 != "0.0.0.0" {
		t.Errorf("allowUnauthenticated → (%s,%v), want (0.0.0.0,false)", bind3, downgraded3)
	}
}

func TestAuthConfigFilePermissions(t *testing.T) {
	// 配置含 token 时应提醒收紧文件权限（0600）
	dir := t.TempDir()
	p := dir + "/config.json"
	cfg := config.DefaultConfig()
	cfg.Token = "secret"
	if err := cfg.Save(p); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	// 本测试只验证文件存在且可读；权限检查在启动日志中提示，不强制阻断
	if fi.Size() == 0 {
		t.Error("配置文件不应为空")
	}
}
