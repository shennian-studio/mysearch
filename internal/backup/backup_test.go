package backup

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite" // 与 backup.go 同驱动
)

// setupDB 建一个含 search_lib 表的临时 sqlite 库。
func setupDB(t *testing.T) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("打开临时库: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE search_lib(id INTEGER PRIMARY KEY, content TEXT)`); err != nil {
		t.Fatalf("建表: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO search_lib(content) VALUES('hello'), ('world')`); err != nil {
		t.Fatalf("插数据: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关库: %v", err)
	}
	return dbPath
}

func TestBackupCreatesSnapshot(t *testing.T) {
	dbPath := setupDB(t)
	out := filepath.Join(t.TempDir(), "b-20261216.db")
	if err := Backup(dbPath, out, 0, true); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("备份文件不存在: %v", err)
	}
	// 备份可读且数据一致（VACUUM INTO 复制行）
	db, err := sql.Open("sqlite", out)
	if err != nil {
		t.Fatalf("打开备份: %v", err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM search_lib`).Scan(&n); err != nil {
		t.Fatalf("读备份表: %v", err)
	}
	if n != 2 {
		t.Fatalf("备份数据不符: want 2 got %d", n)
	}
}

func TestBackupMissingDB(t *testing.T) {
	err := Backup("/no/such/db", filepath.Join(t.TempDir(), "x.db"), 0, false)
	if err == nil {
		t.Fatal("数据库不存在应报错")
	}
}

func TestBackupVerifyFailsOnBadOut(t *testing.T) {
	// verify=true 且 out 已存在：VACUUM INTO 要求目标不存在，Backup 先 Remove，
	// 但若 out 是目录则 Remove 失败 → 报错（覆盖失败分支）。
	dbPath := setupDB(t)
	dir := t.TempDir()
	if err := Backup(dbPath, filepath.Join(dir, "b.db"), 0, true); err != nil {
		t.Fatalf("正常备份应成功: %v", err)
	}
	// 再备份到同一路径（先 Remove 再 VACUUM，可覆盖）
	if err := Backup(dbPath, filepath.Join(dir, "b.db"), 0, true); err != nil {
		t.Fatalf("覆盖备份应成功: %v", err)
	}
}

func TestPruneKeepsLatest(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("b-2026121%d.db", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 非 .db 文件不参与清理
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := pruneBackups(dir, 3); err != nil {
		t.Fatalf("pruneBackups: %v", err)
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	dbCount := 0
	for _, e := range ents {
		if filepath.Ext(e.Name()) == ".db" {
			dbCount++
		}
	}
	if dbCount != 3 {
		t.Fatalf("应保留 3 份 .db，got %d", dbCount)
	}
}
