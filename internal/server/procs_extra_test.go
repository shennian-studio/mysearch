package server

// cmdlineOf（/proc 当前进程）+ bytesTrimNul 补测。

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestCmdlineOfSelf(t *testing.T) {
	pid := os.Getpid()
	got := cmdlineOf(pid)
	if got == "" {
		t.Skip("当前进程 cmdline 读不到")
	}
	// cmdline 应含 go test 或测试二进制
	if !strings.Contains(got, ".test") && !strings.Contains(got, "test") {
		t.Errorf("cmdline 应含 test, got %q", got)
	}
}

func TestCmdlineOfMissing(t *testing.T) {
	if got := cmdlineOf(99999999); got != "" {
		t.Errorf("不存在 pid 应空, got %q", got)
	}
}

func TestBytesTrimNul(t *testing.T) {
	if got := bytesTrimNul([]byte("a\x00b\x00\x00")); string(got) != "a\x00b" {
		t.Errorf("尾 nul 应去除, got %q", got)
	}
	if got := bytesTrimNul(nil); len(got) != 0 {
		t.Errorf("nil 应空, got %v", got)
	}
	if got := bytesTrimNul([]byte{0}); len(got) != 0 {
		t.Errorf("全 nul 应空, got %v", got)
	}
}

func TestUptimeSecOfSelf(t *testing.T) {
	pid := os.Getpid()
	u := uptimeSecOf(pid)
	if u < 0 {
		t.Errorf("uptime 应 >=0, got %d", u)
	}
	_ = strconv.Itoa(pid)
}
