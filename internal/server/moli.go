package server

// 无头浏览器（Moli，CDP）状态检测。
// 只读探测，不发起导航：GET /json/version + /json，再在本机补进程内存（/proc）。
// 远程 CDP 取不到对端进程内存，此时 rss_mb 为 null。

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"mysearch/internal/moli"
)

// handleMoliStatus 探测 Moli 状态。
// cli 模式：moli 可执行 --version + 找正在跑的 moli 进程 RSS（一次性 fetch 跑完即退，多为空）。
// cdp 模式：serve 生命周期快照（运行 / PID / RSS / tab 数 / 版本）。
func (s *Server) handleMoliStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonResp(w, 405, map[string]any{"error": "GET required"})
		return
	}
	q := r.URL.Query()
	mode := strings.TrimSpace(q.Get("mode"))
	if mode == "" {
		mode = s.cfg.Moli.Mode
	}
	if mode == "" {
		mode = "cli"
	}
	bin := strings.TrimSpace(q.Get("bin"))
	if bin == "" {
		bin = s.cfg.Moli.Bin
	}
	if bin == "" {
		bin = "moli"
	}
	out := map[string]any{
		"mode": mode, "bin": bin, "url": s.cfg.Moli.URL, "waitMs": s.cfg.Moli.WaitMs,
		"maxTab": s.cfg.Moli.MaxTab, "memoryLimitMb": s.cfg.Moli.MemoryLimitMb,
		"cookieJar": s.cfg.Moli.CookieJar, "checkedAt": time.Now().Format(time.RFC3339),
	}

	// cdp 模式：常驻 serve 快照
	if mode == "cdp" {
		st := s.moliSrv.Status()
		out["running"] = st.Running
		out["pid"] = st.PID
		out["rss_mb"] = st.RSSMb
		// ServeManager 只管理自己启动的 serve pid；外部 serve（独立启动）时
		// RSS 为 0，扫描 /proc 补真实 moli 进程内存（同机 CDP）。
		if st.RSSMb <= 0 {
			if _, rss, ok := runningMoli(); ok {
				out["rss_mb"] = rss
			}
		}
		out["tabs"] = st.Tabs
		out["version"] = st.Version
		jsonResp(w, 200, out)
		return
	}

	// cli 模式：一次性进程探测
	ver, verr := moli.BinVersion(bin)
	out["ok"] = verr == nil
	out["version"] = strings.TrimSpace(ver)
	if verr != nil {
		out["error"] = verr.Error()
	}
	if pid, rss, ok := runningMoli(); ok {
		out["running"] = true
		out["pid"] = pid
		out["rss_mb"] = rss
	} else {
		out["running"] = false
	}
	jsonResp(w, 200, out)
}

// handleMoliControl 控制 serve 生命周期（action=start|stop|restart），仅 cdp 模式。
func (s *Server) handleMoliControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	if s.cfg.Moli.Mode != "cdp" {
		jsonResp(w, 400, map[string]any{"error": "serve 控制仅 cdp 模式可用（config.moli.mode=cdp）"})
		return
	}
	action := r.URL.Query().Get("action")
	var err error
	switch action {
	case "start":
		err = s.moliSrv.Start()
	case "stop":
		err = s.moliSrv.Stop()
	case "restart":
		err = s.moliSrv.Restart()
	default:
		jsonResp(w, 400, map[string]any{"error": "action 须 start|stop|restart"})
		return
	}
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "action": action, "status": s.moliSrv.Status()})
}

// handleMoliEnforce 施加资源约束：tab 超上限关最旧 tab；RSS 超内存上限重启 serve。
func (s *Server) handleMoliEnforce(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "POST required"})
		return
	}
	if s.cfg.Moli.Mode != "cdp" {
		jsonResp(w, 400, map[string]any{"error": "serve 施限仅 cdp 模式可用（config.moli.mode=cdp）"})
		return
	}
	action, err := s.moliSrv.EnforceLimits()
	if err != nil {
		jsonResp(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, 200, map[string]any{"ok": true, "action": action})
}

// MoliServe 暴露 serve 管理器（main 启动 serve + 监控 goroutine 用）。
func (s *Server) MoliServe() *moli.ServeManager {
	return s.moliSrv
}

// runningMoli 找正在运行的 moli 进程（/proc cmdline 含 moli），返回 PID 与 RSS(MB)。
// 供 CLI 模式显示实时实例内存（一次性 fetch 跑完即退，多为空）。
func runningMoli() (int, float64, bool) {
	procEntries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, 0, false
	}
	for _, e := range procEntries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if _, err := strconv.Atoi(name); err != nil {
			continue
		}
		cmd, err := os.ReadFile("/proc/" + name + "/cmdline")
		if err != nil {
			continue
		}
		s := strings.ReplaceAll(string(cmd), "\x00", " ")
		if !strings.Contains(s, "moli") || strings.Contains(s, "bash") || strings.Contains(s, "grep") {
			continue
		}
		b, err := os.ReadFile("/proc/" + name + "/status")
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "VmRSS:") {
				fl := strings.Fields(line)
				if len(fl) >= 2 {
					kb, _ := strconv.ParseFloat(fl[1], 64)
					p, _ := strconv.Atoi(name)
					return p, kb / 1024, true
				}
			}
		}
	}
	return 0, 0, false
}
