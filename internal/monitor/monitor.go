// Package monitor 实现 myrelay/myapi 经典监控：请求计数 + 状态块 + 供应商统计 + 进程内存。
// 全部真实数据，不造假。计数持久化到 data/counters.json，重启后继续累计。
package monitor

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Overview struct {
	TotalRequests int64   `json:"total_requests"`
	SuccessCount  int64   `json:"success_count"`
	ErrorCount    int64   `json:"error_count"`
	SuccessRate   float64 `json:"success_rate"`
	// AuthFailures 鉴权失败次数（token 缺失/错误）：被爆破或配置错时可见。
	AuthFailures int64 `json:"auth_failures"`
	// RateLimited 限流命中次数：被刷或正常突发都可见。
	RateLimited int64 `json:"rate_limited"`
	// RateLimit 限流运行时状态（活跃客户端数/配额），由 server 层填充。
	RateLimit map[string]any `json:"rate_limit,omitempty"`
}

type ProviderStat struct {
	Name          string  `json:"name"`
	Status        string  `json:"status"` // healthy | cooldown | error
	TotalRequests int64   `json:"total_requests"`
	ErrorRate     float64 `json:"error_rate"`
	Errors        int64   `json:"errors"`
}

type StatusBlock struct {
	State   string `json:"state"` // idle | success | failure | mixed
	Success int64  `json:"success"`
	Failure int64  `json:"failure"`
	Start   int64  `json:"start"`
}

type MemInfo struct {
	AllocMB    float64 `json:"alloc_mb"`    // Go 堆已分配
	TotalAlloc float64 `json:"total_alloc"` // 累计分配
	SysMB      float64 `json:"sys_mb"`      // 向 OS 申请
	RSSMB      float64 `json:"rss_mb"`      // 进程实际物理内存（/proc/self/status VmRSS）
	HWMMB      float64 `json:"hwm_mb"`      // 峰值 RSS
	NumGC      uint32  `json:"num_gc"`
	Goroutines int     `json:"goroutines"`
}

type persisted struct {
	Overview     Overview                  `json:"overview"`
	Providers    map[string]*providerCount `json:"providers"`
	Blocks       map[string]*blockCount    `json:"blocks"`
	AuthFailures int64                     `json:"auth_failures"`
	RateLimited  int64                     `json:"rate_limited"`
}
type providerCount struct {
	Total  int64 `json:"total"`
	Errors int64 `json:"errors"`
}
type blockCount struct {
	Success int64 `json:"success"`
	Failure int64 `json:"failure"`
}

// Monitor 监控器（mutex 串行 + 文件持久化）
type Monitor struct {
	mu            sync.Mutex
	data          persisted
	path          string
	blockMs       int64
	blockCount    int
	maxMemSamples int
	memHistory    []MemSample
}

type MemSample struct {
	At    int64   `json:"at"`
	RSSMB float64 `json:"rss_mb"`
}

func New(path string, blockMinutes, nBlocks int) *Monitor {
	m := &Monitor{
		path:          path,
		blockMs:       int64(blockMinutes) * 60 * 1000,
		blockCount:    nBlocks,
		maxMemSamples: 120,
	}
	if m.blockMs <= 0 {
		m.blockMs = 10 * 60 * 1000
	}
	if m.blockCount <= 0 {
		m.blockCount = 20
	}
	m.load()
	// 文件不存在时 load 直接 return，Providers/Blocks 仍为 nil，首次 Record 必 panic。
	// 这里统一兜底保证 map 非 nil（注意 blockCount 参数遮蔽了同名类型，用字面量建）。
	if m.data.Providers == nil {
		m.data.Providers = map[string]*providerCount{}
	}
	if m.data.Blocks == nil {
		m.data.Blocks = make(map[string]*blockCount)
	}
	return m
}

func (m *Monitor) load() {
	b, err := os.ReadFile(m.path)
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &m.data)
	if m.data.Providers == nil {
		m.data.Providers = map[string]*providerCount{}
	}
	if m.data.Blocks == nil {
		m.data.Blocks = map[string]*blockCount{}
	}
}

func (m *Monitor) save() {
	if dir := filepath.Dir(m.path); dir != "." && dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	b, _ := json.MarshalIndent(m.data, "", "  ")
	_ = os.WriteFile(m.path, b, 0o644)
}

func (m *Monitor) blockStart(ts int64) int64 { return (ts / m.blockMs) * m.blockMs }

// Record 记录一次请求（status 200 = 成功，其余失败）
func (m *Monitor) Record(status int, provider string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data.Overview.TotalRequests++
	if status == 200 {
		m.data.Overview.SuccessCount++
	} else {
		m.data.Overview.ErrorCount++
	}
	if m.data.Overview.TotalRequests > 0 {
		m.data.Overview.SuccessRate = float64(m.data.Overview.SuccessCount) * 100 / float64(m.data.Overview.TotalRequests)
	}
	pc := m.data.Providers[provider]
	if pc == nil {
		pc = &providerCount{}
		m.data.Providers[provider] = pc
	}
	pc.Total++
	if status != 200 {
		pc.Errors++
	}
	bk := fmt.Sprint(m.blockStart(time.Now().UnixMilli()))
	bc := m.data.Blocks[bk]
	if bc == nil {
		bc = &blockCount{}
		m.data.Blocks[bk] = bc
	}
	if status == 200 {
		bc.Success++
	} else {
		bc.Failure++
	}
	m.save()
}

// RecordRateLimited 记录一次限流命中（不计入请求统计，避免污染成功率）。
func (m *Monitor) RecordRateLimited() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data.RateLimited++
	m.save()
}

// RateLimitedCount 返回累计限流命中次数。
func (m *Monitor) RateLimitedCount() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data.RateLimited
}

// RecordAuthFailure 记录一次鉴权失败（不计入请求统计，避免污染成功率）。
// 被爆破 / token 配置错误时可通过 /api/monitor/overview 观察到。
func (m *Monitor) RecordAuthFailure() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data.AuthFailures++
	m.save()
}

// AuthFailureCount 返回累计鉴权失败次数。
func (m *Monitor) AuthFailureCount() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data.AuthFailures
}

func (m *Monitor) Overview() Overview {
	m.mu.Lock()
	defer m.mu.Unlock()
	ov := m.data.Overview
	ov.AuthFailures = m.data.AuthFailures
	ov.RateLimited = m.data.RateLimited
	return ov
}

func (m *Monitor) StatusBlocks() []StatusBlock {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UnixMilli()
	current := m.blockStart(now)
	out := []StatusBlock{}
	for i := m.blockCount - 1; i >= 0; i-- {
		start := current - int64(i)*m.blockMs
		bc := m.data.Blocks[fmt.Sprint(start)]
		if bc == nil {
			bc = &blockCount{}
		}
		state := "idle"
		if bc.Success+bc.Failure > 0 {
			if bc.Failure == 0 {
				state = "success"
			} else if bc.Success == 0 {
				state = "failure"
			} else {
				state = "mixed"
			}
		}
		out = append(out, StatusBlock{State: state, Success: bc.Success, Failure: bc.Failure, Start: start})
	}
	return out
}

func (m *Monitor) ProviderStats() []ProviderStat {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []ProviderStat{}
	for name, pc := range m.data.Providers {
		er := float64(0)
		if pc.Total > 0 {
			er = float64(pc.Errors) * 100 / float64(pc.Total)
		}
		status := "healthy"
		if er > 10 {
			status = "error"
		} else if er > 0 {
			status = "cooldown"
		}
		out = append(out, ProviderStat{Name: name, Status: status, TotalRequests: pc.Total, ErrorRate: er, Errors: pc.Errors})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TotalRequests > out[j].TotalRequests })
	return out
}

// Memory 读取进程内存（Go runtime + /proc/self/status）
func (m *Monitor) Memory() MemInfo {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	info := MemInfo{
		AllocMB:    float64(ms.Alloc) / 1048576,
		TotalAlloc: float64(ms.TotalAlloc) / 1048576,
		SysMB:      float64(ms.Sys) / 1048576,
		NumGC:      ms.NumGC,
		Goroutines: runtime.NumGoroutine(),
	}
	if rss, hwm, ok := readProcStatusFn(); ok {
		info.RSSMB = rss
		info.HWMMB = hwm
	}
	// 采样历史
	m.mu.Lock()
	m.memHistory = append(m.memHistory, MemSample{At: time.Now().Unix(), RSSMB: info.RSSMB})
	if len(m.memHistory) > m.maxMemSamples {
		m.memHistory = m.memHistory[1:]
	}
	m.mu.Unlock()
	return info
}

func (m *Monitor) MemoryHistory() []MemSample {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]MemSample{}, m.memHistory...)
}

// readProcStatusFn 读取进程 RSS/HWM（可替换，测试注入 fake 避免依赖 /proc）。
var readProcStatusFn = readProcStatus

func readProcStatus() (rss, hwm float64, ok bool) {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				rss, _ = strconv.ParseFloat(fields[1], 64)
				rss /= 1024
			}
		} else if strings.HasPrefix(line, "VmHWM:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				hwm, _ = strconv.ParseFloat(fields[1], 64)
				hwm /= 1024
			}
		}
	}
	return rss, hwm, rss > 0
}
