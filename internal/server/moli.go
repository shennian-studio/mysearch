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

// handleMoliStatus 探测 Moli（纯 CLI）。
// 检测 moli 可执行 + --version，并找正在跑的 moli 进程 RSS（一次性 fetch 跑完即退）。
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
	}

	// cli 模式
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
	out["checkedAt"] = time.Now().Format(time.RFC3339)
	jsonResp(w, 200, out)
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
