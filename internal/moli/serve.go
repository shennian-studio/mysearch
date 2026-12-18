// Package moli 提供 moli 无头浏览器 CLI 的调用封装。
//
// serve.go — moli serve（cdp 常驻）生命周期管理与资源控制：
//   - Start / Stop / Restart：起 / 停 / 重启 serve 子进程（幂等、可重入）。
//   - Status：一次快照（运行 / PID / RSS MB / tab 数 / 浏览器版本）。
//   - EnforceLimits：tab 超上限关最旧 tab；RSS 超内存上限重启回收。
//   - cookie 落盘：serve 优雅关闭时写 --cookie-jar，下次启动复用，不再每次新 cookie。
//
// CDP 接口全部走 HTTP（/json/version、/json、/json/close/<id>），无 WebSocket 依赖；
// 进程内存读 /proc/<pid>/status。只管理一个 serve 实例（单例）。
package moli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ServeConfig 是 serve 生命周期参数（由 config.Moli 派生），无魔法值。
type ServeConfig struct {
	Bin           string        // moli 可执行路径，空则 "moli"（走 PATH）
	URL           string        // CDP 地址，如 http://127.0.0.1:9222（缺省补 9222）
	CookieJar     string        // 优雅关闭 cookie 落盘路径（--cookie-jar）；空则不持久化
	MaxTab        int           // tab 上限，<=0 用默认 8
	MemoryLimitMb int           // 进程 RSS 上限，<=0 用默认 1024
	StartTimeout  time.Duration // 等待 CDP 就绪超时，<=0 用默认 15s
}

// DefaultServe 返回带默认值的 ServeConfig。
func DefaultServe(bin, u, jar string) ServeConfig {
	return ServeConfig{Bin: bin, URL: u, CookieJar: jar, MaxTab: 8, MemoryLimitMb: 1024, StartTimeout: 15 * time.Second}
}

// procRSSFn 读进程 RSS（可替换，测试注入固定值避免真实 /proc 依赖）。
var procRSSFn = processRSS

// ServeStatus 是一次状态快照（监控用，字段稳定可序列化）。
type ServeStatus struct {
	Running   bool      `json:"running"`
	PID       int       `json:"pid,omitempty"`
	RSSMb     float64   `json:"rss_mb,omitempty"`
	Tabs      int       `json:"tabs"`
	Version   string    `json:"version,omitempty"`
	URL       string    `json:"url"`
	CheckedAt time.Time `json:"checked_at"`
}

// ServeManager 管理 moli serve 子进程：起 / 停 / 重启 + 状态监控（CDP /json + /proc RSS）。
// 并发安全（mu 保护 cmd/pid）；Status/EnforceLimits 只读探测不持锁过久。
type ServeManager struct {
	mu   sync.Mutex
	cfg  ServeConfig
	cmd  *exec.Cmd
	pid  int
	http *http.Client
}

// NewServeManager 构造管理器，参数缺失补默认值。
func NewServeManager(cfg ServeConfig) *ServeManager {
	if cfg.Bin == "" {
		cfg.Bin = "moli"
	}
	if cfg.URL == "" {
		cfg.URL = "http://127.0.0.1:9222"
	}
	if cfg.MaxTab <= 0 {
		cfg.MaxTab = 8
	}
	if cfg.MemoryLimitMb <= 0 {
		cfg.MemoryLimitMb = 1024
	}
	if cfg.StartTimeout <= 0 {
		cfg.StartTimeout = 15 * time.Second
	}
	return &ServeManager{cfg: cfg, http: &http.Client{Timeout: 3 * time.Second}}
}

// Start 启动 serve（幂等：已在跑则 no-op 返回 nil）。
// serve 长驻后台，cookie 落盘由 --cookie-jar 承担（优雅关闭写文件，下次复用）。
func (m *ServeManager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.isRunningLocked() {
		return nil
	}
	args := []string{"serve", "--host", "127.0.0.1", "--port", strconv.Itoa(servePort(m.cfg.URL))}
	if m.cfg.CookieJar != "" {
		args = append(args, "--cookie-jar", m.cfg.CookieJar)
	}
	cmd := exec.Command(m.cfg.Bin, args...)
	// 子进程 stdout/stderr 继承父进程（main 已把 stderr 指向日志文件）；serve 长驻不占终端。
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("moli serve start: %w", err)
	}
	m.cmd, m.pid = cmd, cmd.Process.Pid
	// 等 CDP 就绪（/json/version 可达），避免调用方立刻撞未就绪。
	if err := m.waitReadyLocked(m.cfg.StartTimeout); err != nil {
		_ = cmd.Process.Kill()
		m.cmd, m.pid = nil, 0
		return err
	}
	return nil
}

// Stop 停止 serve（未在跑则 no-op）。
func (m *ServeManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.pid == 0 || m.cmd == nil {
		return nil
	}
	// 先优雅（SIGTERM，触发 --cookie-jar 落盘），超时后强杀。
	proc := m.cmd.Process
	_ = proc.Signal(os.Interrupt)
	done := make(chan struct{})
	go func() {
		_ = m.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = proc.Kill()
		<-done
	}
	m.cmd, m.pid = nil, 0
	return nil
}

// Restart 停后重启（内存回收 / 配置变更生效）。
func (m *ServeManager) Restart() error {
	if err := m.Stop(); err != nil {
		return err
	}
	return m.Start()
}

// Healthy 探测 serve 健康：自己启动的进程在跑 + CDP /json/version 可达。
// 供监控周期自动拉起（管理闭环）；进程死 / CDP 无响应都视为不健康。
func (m *ServeManager) Healthy() bool {
	if !m.Status().Running {
		return false
	}
	return m.browserVersion() != ""
}

// Status 返回一次快照（运行 / PID / RSS / tab 数 / 版本）。
func (m *ServeManager) Status() ServeStatus {
	m.mu.Lock()
	pid := m.pid
	running := m.isRunningLocked()
	m.mu.Unlock()

	st := ServeStatus{Running: running, URL: m.cfg.URL, CheckedAt: time.Now()}
	if !running {
		return st
	}
	st.PID = pid
	st.RSSMb = procRSSFn(pid)
	st.Version = m.browserVersion()
	st.Tabs = m.targetCount()
	return st
}

// EnforceLimits 按 MaxTab / MemoryLimitMb 施加资源约束，返回采取的动作（无动作返回 ""）。
//   - tab 超上限：关闭最旧 tab（/json/close/<id>）。
//   - RSS 超内存上限：重启 serve（回收全部页/缓存）。
func (m *ServeManager) EnforceLimits() (string, error) {
	st := m.Status()
	if !st.Running {
		return "", nil
	}
	if st.RSSMb > float64(m.cfg.MemoryLimitMb) {
		if err := m.Restart(); err != nil {
			return "", fmt.Errorf("memory limit restart: %w", err)
		}
		return fmt.Sprintf("restart: rss %.0fMB > %dMB", st.RSSMb, m.cfg.MemoryLimitMb), nil
	}
	if st.Tabs > m.cfg.MaxTab {
		n := st.Tabs - m.cfg.MaxTab
		if closed := m.closeOldestTabs(n); closed > 0 {
			return fmt.Sprintf("close_tabs: %d", closed), nil
		}
	}
	return "", nil
}

// closeOldestTabs 关闭最多 n 个最旧 tab（按 /json 顺序取前 n 个 page target）。
func (m *ServeManager) closeOldestTabs(n int) int {
	targets, err := m.targets()
	if err != nil {
		return 0
	}
	closed := 0
	for _, t := range targets {
		if closed >= n {
			break
		}
		if t.Type != "page" {
			continue
		}
		if m.closeTarget(t.ID) {
			closed++
		}
	}
	return closed
}

func (m *ServeManager) closeTarget(id string) bool {
	u := m.cfg.URL + "/json/close/" + url.PathEscape(id)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (m *ServeManager) targetCount() int {
	ts, err := m.targets()
	if err != nil {
		return 0
	}
	return len(ts)
}

func (m *ServeManager) browserVersion() string {
	var v struct {
		Browser string `json:"Browser"`
	}
	if err := m.getJSON(m.cfg.URL+"/json/version", &v); err != nil {
		return ""
	}
	return v.Browser
}

func (m *ServeManager) targets() ([]cdpTarget, error) {
	var ts []cdpTarget
	if err := m.getJSON(m.cfg.URL+"/json", &ts); err != nil {
		return nil, err
	}
	return ts, nil
}

func (m *ServeManager) getJSON(u string, into any) error {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", u, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(into)
}

// isRunningLocked 判断 serve 进程是否仍在跑（须持锁调用）。
func (m *ServeManager) isRunningLocked() bool {
	if m.cmd == nil || m.pid == 0 {
		return false
	}
	// 信号 0 探测：进程存在且非僵尸即视为活。
	if err := m.cmd.Process.Signal(syscall.Signal(0)); err != nil {
		// os.ErrProcessDone / 无权限都视为不在跑。
		m.cmd, m.pid = nil, 0
		return false
	}
	return true
}

// waitReadyLocked 轮询 CDP /json/version 直到可达或超时（须持锁调用）。
func (m *ServeManager) waitReadyLocked(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if m.isRunningLocked() && m.browserVersion() != "" {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	return fmt.Errorf("moli serve not ready after %s", timeout)
}

// cdpTarget 是 CDP /json 的 target 条目（只取需要的字段）。
type cdpTarget struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

// servePort 从 CDP URL 解析端口（默认 9222）。
func servePort(raw string) int {
	u, err := url.Parse(raw)
	if err != nil {
		return 9222
	}
	p := u.Port()
	if p == "" {
		return 9222
	}
	n, err := strconv.Atoi(p)
	if err != nil || n <= 0 {
		return 9222
	}
	return n
}

// processRSS 读 /proc/<pid>/status 的 VmRSS，单位 MB；读不到返回 0。
func processRSS(pid int) float64 {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		fl := strings.Fields(line)
		if len(fl) < 2 {
			return 0
		}
		kb, err := strconv.ParseFloat(fl[1], 64)
		if err != nil {
			return 0
		}
		return kb / 1024
	}
	return 0
}
