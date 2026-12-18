package server

// runningMoli 真实 /proc 扫描补测（当前无 moli 进程 → false 或格式对）。

import (
	"testing"
)

func TestRunningMoli(t *testing.T) {
	pid, rss, ok := runningMoli()
	if ok {
		if pid <= 0 || rss < 0 {
			t.Errorf("找到 moli 进程但格式异常: pid=%d rss=%v", pid, rss)
		}
	} else {
		t.Log("当前无 moli 进程（预期，测试环境）")
	}
}
