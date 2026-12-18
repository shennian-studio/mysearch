package backup

// Backup verify+keep 组合补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackupVerifyKeep(t *testing.T) {
	dbPath := setupDB(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "b-20261217.db")
	if err := Backup(dbPath, out, 3, true); err != nil {
		t.Fatalf("verify+keep 备份失败: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("备份文件不存在: %v", err)
	}
	// 再备份一份旧时间戳 → keep=3 应保留两份
	old := filepath.Join(dir, "b-20261216.db")
	if err := Backup(dbPath, old, 3, true); err != nil {
		t.Fatalf("旧备份失败: %v", err)
	}
	ents, _ := os.ReadDir(dir)
	n := 0
	for _, e := range ents {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".db" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("应保留 2 份, got %d", n)
	}
}
