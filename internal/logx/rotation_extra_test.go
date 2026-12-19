package logx

// 轮转与热切换日志目录补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotation(t *testing.T) {
	dir := t.TempDir()
	l := New(dir)
	l.SetRotation(100, 3) // 100 字节上限，保留 3 份
	// 写足够多触发轮转
	for i := 0; i < 20; i++ {
		l.System(Info, "test", map[string]any{"i": i})
	}
	base := filepath.Join(dir, "system.log")
	if _, err := os.Stat(base + ".1"); err != nil {
		t.Errorf("应产生 .1 轮转文件: %v", err)
	}
	// 备份数不超过 3
	for i := 4; i <= 10; i++ {
		if _, err := os.Stat(base + "." + itoa(i)); err == nil {
			t.Errorf("不应保留 .%d（超过 backups）", i)
		}
	}
}

func TestSetDir(t *testing.T) {
	d1 := t.TempDir()
	d2 := filepath.Join(t.TempDir(), "sub")
	l := New(d1)
	l.SetDir(d2)
	l.System(Info, "after-switch", nil)
	// 新目录应生成 system.log
	if _, err := os.Stat(filepath.Join(d2, "system.log")); err != nil {
		t.Errorf("SetDir 后应写新目录: %v", err)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [8]byte
	n := len(b)
	for i > 0 {
		n--
		b[n] = byte('0' + i%10)
		i /= 10
	}
	return string(b[n:])
}
