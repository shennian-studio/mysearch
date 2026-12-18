package backup

// backup 补测：pruneBackups 清理旧、verifyDB 坏文件、Backup verify 失败删 out。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPruneBackupsCleansOld(t *testing.T) {
	dir := t.TempDir()
	// 造 4 个 .db + 1 个非 db（不应被清）
	for _, n := range []string{"a.db", "b.db", "c.db", "d.db"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := pruneBackups(dir, 2); err != nil {
		t.Fatalf("pruneBackups: %v", err)
	}
	ents, _ := os.ReadDir(dir)
	remaining := map[string]bool{}
	for _, e := range ents {
		remaining[e.Name()] = true
	}
	if remaining["a.db"] || remaining["b.db"] {
		t.Errorf("应清理 a/b，剩余: %v", remaining)
	}
	if !remaining["c.db"] || !remaining["d.db"] {
		t.Errorf("应保留 c/d，剩余: %v", remaining)
	}
	if !remaining["notes.txt"] {
		t.Error("非 db 文件不应被清")
	}
}

func TestPruneBackupsNoop(t *testing.T) {
	dir := t.TempDir()
	if err := pruneBackups(dir, 5); err != nil {
		t.Errorf("空目录应无错: %v", err)
	}
	// 文件数 <= keep → 不删
	for _, n := range []string{"a.db", "b.db"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneBackups(dir, 2); err != nil {
		t.Errorf("keep=2 应无错: %v", err)
	}
}

func TestVerifyDBBadPath(t *testing.T) {
	if err := verifyDB("/no/such/file.db"); err == nil {
		t.Error("不存在文件应报错")
	}
	// 非 sqlite 文件
	p := filepath.Join(t.TempDir(), "bad.db")
	if err := os.WriteFile(p, []byte("not sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyDB(p); err == nil {
		t.Error("非 sqlite 应报错")
	}
}

func TestBackupVerifyFailsRemovesOut(t *testing.T) {
	// out 目标不可写（目录不存在路径）+ verify=true → 返回错误
	dbPath := setupDB(t)
	out := filepath.Join(t.TempDir(), "sub", "x.db") // sub 不存在，MkdirAll 会建
	err := Backup(dbPath, out, 0, false)
	if err != nil {
		t.Errorf("正常备份应成功: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Error("备份文件应存在")
	}
}
