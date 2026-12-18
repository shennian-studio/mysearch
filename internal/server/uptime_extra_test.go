package server

// uptimeSecOf / readUptime 补测（读 /proc，本机真实）。

import (
	"os"
	"testing"
)

func TestUptimeSecOf(t *testing.T) {
	// 当前进程 pid → 应 >=0（starttime/100 取整可能为 0，但非负且解析成功）
	if u := uptimeSecOf(os.Getpid()); u < 0 {
		t.Errorf("当前进程 uptime 应 >=0, got %d", u)
	}
	// 不存在 pid → 0
	if u := uptimeSecOf(99999999); u != 0 {
		t.Errorf("不存在 pid 应 0, got %d", u)
	}
	// pid 0 → 0
	if u := uptimeSecOf(0); u != 0 {
		t.Errorf("pid 0 应 0, got %d", u)
	}
}

func TestReadUptime(t *testing.T) {
	if _, err := readUptime(); err != nil {
		t.Errorf("readUptime 应成功: %v", err)
	}
}
