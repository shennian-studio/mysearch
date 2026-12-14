// Package server 内部：读取 /proc 形成运行时内存/子进程视图。
// 用于 /api/memory/processes：mysearch 自身 + moli / echproxy 等中间件子进程
// 的 RSS/VMS，方便运维看内存分布。
package server

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// procStatus 解析 /proc/<pid>/status 的关键字段。
type procStatus struct {
	Name   string
	State  string
	Ppid   int
	VmRSS  int // kB
	VmSize int // kB
	VmPeak int // kB
}

// readProcStatus 读单个进程的 /proc/<pid>/status。
func readProcStatus(pid int) (procStatus, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return procStatus{}, err
	}
	var s procStatus
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "Name:"):
			s.Name = strings.TrimSpace(strings.TrimPrefix(line, "Name:"))
		case strings.HasPrefix(line, "State:"):
			s.State = strings.TrimSpace(strings.TrimPrefix(line, "State:"))
		case strings.HasPrefix(line, "PPid:"):
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "PPid:")))
			s.Ppid = n
		case strings.HasPrefix(line, "VmRSS:"):
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "VmRSS:"), " kB")))
			s.VmRSS = n
		case strings.HasPrefix(line, "VmSize:"):
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "VmSize:"), " kB")))
			s.VmSize = n
		case strings.HasPrefix(line, "VmPeak:"):
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "VmPeak:"), " kB")))
			s.VmPeak = n
		}
	}
	return s, nil
}

// cmdlineOf 读 /proc/<pid>/cmdline（NUL 分隔）。
func cmdlineOf(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(string(bytesTrimNul(b)), "\x00", " ")
}

func bytesTrimNul(b []byte) []byte {
	for len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	return b
}

// uptimeSecOf 从 /proc/<pid>/stat + /proc/uptime 估算运行秒数。
func uptimeSecOf(pid int) int64 {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	fs := strings.Fields(string(b))
	// stat 格式: pid (comm) state ppid pgrp session tty_nr ... starttime(第 22 个字段，1-based)
	if len(fs) < 22 {
		return 0
	}
	starttime, err := strconv.ParseInt(fs[21], 10, 64)
	if err != nil {
		return 0
	}
	up, err := readUptime()
	if err != nil {
		return 0
	}
	// starttime 是 jiffies； uptime 秒
	const ticks = 100
	return int64(up) - starttime/ticks
}

func readUptime() (float64, error) {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, err
	}
	fs := strings.Fields(string(b))
	if len(fs) == 0 {
		return 0, fmt.Errorf("empty uptime")
	}
	return strconv.ParseFloat(fs[0], 64)
}

// findPidsByName 用 pgrep -f 查匹配进程名的 pid 列表。
func findPidsByName(name string) []int {
	out, err := exec.Command("pgrep", "-f", name).Output()
	if err != nil || len(out) == 0 {
		return nil
	}
	var pids []int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if p, err := strconv.Atoi(strings.TrimSpace(line)); err == nil {
			pids = append(pids, p)
		}
	}
	return pids
}

// ProcessInfo 单个进程的内存/运行概览。
type ProcessInfo struct {
	Pid     int     `json:"pid"`
	Ppid    int     `json:"ppid"`
	Name    string  `json:"name"`
	Cmdline string  `json:"cmdline"`
	State   string  `json:"state"`
	RssMB   float64 `json:"rss_mb"`
	VmsMB   float64 `json:"vms_mb"`
	PeakMB  float64 `json:"peak_mb"`
	Uptime  int64   `json:"uptime_sec"`
	Self    bool    `json:"self"` // 是否本进程
}

// selfProcess 本进程概览（Go 运行时 + /proc）。
func selfProcess() ProcessInfo {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	pid := os.Getpid()
	s, err := readProcStatus(pid)
	if err != nil {
		return ProcessInfo{Pid: pid, Self: true, Name: "mysearch", Cmdline: cmdlineOf(pid)}
	}
	return ProcessInfo{
		Pid:     pid,
		Ppid:    s.Ppid,
		Name:    s.Name,
		Cmdline: cmdlineOf(pid),
		State:   s.State,
		RssMB:   float64(s.VmRSS) / 1024,
		VmsMB:   float64(s.VmSize) / 1024,
		PeakMB:  float64(s.VmPeak) / 1024,
		Uptime:  uptimeSecOf(pid),
		Self:    true,
	}
}

// Processes 返回本进程 + 匹配 moli/echproxy 的子进程概览。
func Processes() []ProcessInfo {
	var out []ProcessInfo
	out = append(out, selfProcess())

	for _, name := range []string{"moli", "echproxy"} {
		for _, pid := range findPidsByName(name) {
			if pid == os.Getpid() {
				continue
			}
			s, err := readProcStatus(pid)
			if err != nil {
				continue
			}
			out = append(out, ProcessInfo{
				Pid:     pid,
				Ppid:    s.Ppid,
				Name:    s.Name,
				Cmdline: cmdlineOf(pid),
				State:   s.State,
				RssMB:   float64(s.VmRSS) / 1024,
				VmsMB:   float64(s.VmSize) / 1024,
				PeakMB:  float64(s.VmPeak) / 1024,
				Uptime:  uptimeSecOf(pid),
			})
		}
	}
	return out
}
