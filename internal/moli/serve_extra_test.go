package moli

// serve.go 生命周期与资源控制：注入 httptest CDP 端点，覆盖纯逻辑与 HTTP 分支。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestDefaultServe(t *testing.T) {
	c := DefaultServe("/bin/moli", "http://127.0.0.1:9999", "/tmp/jar")
	if c.MaxTab != 8 || c.MemoryLimitMb != 1024 || c.StartTimeout != 15*time.Second {
		t.Errorf("默认值异常: %+v", c)
	}
}

func TestNewServeManagerDefaults(t *testing.T) {
	m := NewServeManager(ServeConfig{})
	if m.cfg.Bin != "moli" || m.cfg.URL != "http://127.0.0.1:9222" || m.cfg.MaxTab != 8 || m.cfg.MemoryLimitMb != 1024 {
		t.Errorf("默认补全异常: %+v", m.cfg)
	}
}

func TestServePort(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"http://127.0.0.1:9222", 9222},
		{"http://127.0.0.1:10090", 10090},
		{"http://127.0.0.1", 9222},
		{":::", 9222},
		{"", 9222},
	}
	for _, c := range cases {
		if got := servePort(c.in); got != c.want {
			t.Errorf("servePort(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// newCDPManager 起一个 httptest CDP 端点 + 指向它的 ServeManager。
func newCDPManager(t *testing.T, handler http.Handler) (*httptest.Server, *ServeManager) {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	m := &ServeManager{cfg: ServeConfig{URL: ts.URL}, http: ts.Client()}
	return ts, m
}

func TestGetJSONOK(t *testing.T) {
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"Browser": "Chrome/130"})
	}))
	var v struct{ Browser string }
	if err := m.getJSON(m.cfg.URL+"/json/version", &v); err != nil {
		t.Fatalf("getJSON 失败: %v", err)
	}
	if v.Browser != "Chrome/130" {
		t.Errorf("Browser = %q", v.Browser)
	}
}

func TestGetJSONStatusErr(t *testing.T) {
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	if err := m.getJSON(m.cfg.URL+"/json/version", &struct{}{}); err == nil {
		t.Error("500 应返回错误")
	}
}

func TestBrowserVersion(t *testing.T) {
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"Browser": "Chrome/130"})
	}))
	if v := m.browserVersion(); v != "Chrome/130" {
		t.Errorf("browserVersion = %q", v)
	}
}

func TestTargetCountAndTargets(t *testing.T) {
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]cdpTarget{
			{ID: "a", Type: "page", URL: "https://x.com"},
			{ID: "b", Type: "page", URL: "https://y.com"},
		})
	}))
	if n := m.targetCount(); n != 2 {
		t.Errorf("targetCount = %d", n)
	}
	ts, err := m.targets()
	if err != nil || len(ts) != 2 {
		t.Errorf("targets 失败: %v len=%d", err, len(ts))
	}
}

func TestCloseTarget(t *testing.T) {
	calls := 0
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if !strings.HasPrefix(r.URL.Path, "/json/close/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	if !m.closeTarget("abc") {
		t.Error("closeTarget 应成功")
	}
	if calls != 1 {
		t.Errorf("calls = %d", calls)
	}
}

func TestCloseOldestTabs(t *testing.T) {
	var closed []string
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json" {
			_ = json.NewEncoder(w).Encode([]cdpTarget{
				{ID: "p1", Type: "page"},
				{ID: "other", Type: "other"}, // 非 page 跳过
				{ID: "p2", Type: "page"},
			})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/json/close/") {
			closed = append(closed, strings.TrimPrefix(r.URL.Path, "/json/close/"))
			w.WriteHeader(http.StatusOK)
			return
		}
	}))
	// 关 1 个 page → 只关 p1（顺序第一个 page）
	if n := m.closeOldestTabs(1); n != 1 {
		t.Errorf("closeOldestTabs = %d", n)
	}
	if len(closed) != 1 || closed[0] != "p1" {
		t.Errorf("closed = %v", closed)
	}
}

func TestStatusNotRunning(t *testing.T) {
	m := NewServeManager(ServeConfig{})
	st := m.Status()
	if st.Running {
		t.Error("未启动应为 Running=false")
	}
}

func TestStatusRunning(t *testing.T) {
	// 真实子进程（sleep）→ isRunningLocked 为 true；CDP 端点返回版本与 targets。
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"Browser": "Chrome/130"})
			return
		}
		_ = json.NewEncoder(w).Encode([]cdpTarget{{ID: "p1", Type: "page"}})
	}))
	cmd := exec.Command("sleep", "10")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	m.cmd, m.pid = cmd, cmd.Process.Pid
	old := procRSSFn
	t.Cleanup(func() { procRSSFn = old })
	procRSSFn = func(pid int) float64 { return 123.4 }

	st := m.Status()
	if !st.Running {
		t.Fatal("应 Running=true")
	}
	if st.PID != cmd.Process.Pid {
		t.Errorf("PID = %d", st.PID)
	}
	if st.RSSMb != 123.4 {
		t.Errorf("RSSMb = %v", st.RSSMb)
	}
	if st.Tabs != 1 {
		t.Errorf("Tabs = %d", st.Tabs)
	}
	if st.Version != "Chrome/130" {
		t.Errorf("Version = %q", st.Version)
	}
}

func TestEnforceLimitsNotRunning(t *testing.T) {
	m := NewServeManager(ServeConfig{})
	if act, err := m.EnforceLimits(); err != nil || act != "" {
		t.Errorf("未运行应无动作: %q %v", act, err)
	}
}

func TestEnforceLimitsRSSOverflow(t *testing.T) {
	cmd := exec.Command("sleep", "10")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	old := procRSSFn
	t.Cleanup(func() { procRSSFn = old })
	procRSSFn = func(pid int) float64 { return 99999 }

	// Bin 不存在 → Restart 的 Start 失败 → 返回错误分支。
	m := &ServeManager{cfg: ServeConfig{Bin: "/nonexistent/moli", MemoryLimitMb: 100, StartTimeout: 100 * time.Millisecond},
		cmd: cmd, pid: cmd.Process.Pid, http: http.DefaultClient}
	if _, err := m.EnforceLimits(); err == nil {
		t.Error("RSS 超限且重启失败应返回错误")
	}
}

func TestProcessRSSReal(t *testing.T) {
	if v := processRSS(1); v < 0 {
		t.Errorf("pid=1 的 RSS 不应为负: %v", v)
	}
	if v := processRSS(-1); v != 0 {
		t.Errorf("非法 pid 应 0: %v", v)
	}
}

func TestHealthy(t *testing.T) {
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"Browser": "Chrome/130"})
	}))
	// 未运行 → 不健康
	if m.Healthy() {
		t.Error("未运行应不健康")
	}
}

func TestWaitReadyLocked(t *testing.T) {
	// 真实子进程 + CDP 返回 version → 立即就绪
	_, m := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"Browser": "Chrome/130"})
	}))
	cmd := exec.Command("sleep", "10")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	m.cmd, m.pid = cmd, cmd.Process.Pid
	if err := m.waitReadyLocked(2 * time.Second); err != nil {
		t.Errorf("就绪应无错: %v", err)
	}

	// 超时：CDP 返回 500（browserVersion=""）→ 超时报错
	_, m2 := newCDPManager(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	cmd2 := exec.Command("sleep", "10")
	if err := cmd2.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd2.Process.Kill() })
	m2.cmd, m2.pid = cmd2, cmd2.Process.Pid
	if err := m2.waitReadyLocked(100 * time.Millisecond); err == nil {
		t.Error("CDP 不可达应超时报错")
	}
}
