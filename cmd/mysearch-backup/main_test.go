package main

// mysearch-backup 入口层测试：参数分支、备份/恢复、错误路径。

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// makeDB 造一个含 search_lib 表的 SQLite 库
func makeDB(t *testing.T, path string, rows int) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS search_lib (
		content_hash TEXT PRIMARY KEY, title TEXT, url TEXT, snippet TEXT)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < rows; i++ {
		_, err := db.Exec(`INSERT OR REPLACE INTO search_lib VALUES (?,?,?,?)`,
			"hash"+string(rune('a'+i)), "标题"+string(rune('A'+i)), "http://x/"+string(rune('0'+i)), "摘要")
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunUsageError(t *testing.T) {
	var buf bytes.Buffer
	err := run(&buf, options{})
	if !errors.Is(err, errUsage) {
		t.Errorf("无参数应返回 errUsage，实际 %v", err)
	}
}

func TestRunBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "search_lib.db")
	out := filepath.Join(dir, "backup.db")
	makeDB(t, dbPath, 3)

	var buf bytes.Buffer
	if err := run(&buf, options{dbPath: dbPath, out: out, verify: true}); err != nil {
		t.Fatalf("备份失败: %v", err)
	}
	if !strings.Contains(buf.String(), "已备份") {
		t.Errorf("输出应含「已备份」，实际 %q", buf.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("备份文件应存在: %v", err)
	}
	// 备份内容应与源库行数一致
	db, err := sql.Open("sqlite", out)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM search_lib`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("备份行数 = %d, want 3", n)
	}
}

func TestRunBackupMissingDB(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	err := run(&buf, options{
		dbPath: filepath.Join(dir, "nonexistent.db"),
		out:    filepath.Join(dir, "out.db"),
	})
	if err == nil {
		t.Error("源库不存在时应报错")
	}
}

func TestRunRestore(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "search_lib.db")
	backupPath := filepath.Join(dir, "backup.db")
	makeDB(t, dbPath, 2)
	makeDB(t, backupPath, 5)

	var buf bytes.Buffer
	if err := run(&buf, options{dbPath: dbPath, restore: backupPath}); err != nil {
		t.Fatalf("恢复失败: %v", err)
	}
	if !strings.Contains(buf.String(), "已恢复") {
		t.Errorf("输出应含「已恢复」，实际 %q", buf.String())
	}
	// 恢复后行数应为备份的 5 行
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM search_lib`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 5 {
		t.Errorf("恢复后行数 = %d, want 5", n)
	}
	// 恢复前的副本应保留（恢复错了能回头）
	matches, _ := filepath.Glob(dbPath + ".pre-restore-*")
	if len(matches) == 0 {
		t.Error("恢复前应保留当前库副本")
	}
}

func TestRunRestoreMissingBackup(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	err := run(&buf, options{
		dbPath:  filepath.Join(dir, "search_lib.db"),
		restore: filepath.Join(dir, "missing.db"),
	})
	if err == nil {
		t.Error("备份文件不存在时应报错")
	}
}

// TestCopyFileSrcMissing copyFile 源不存在 → 报错。
func TestCopyFileSrcMissing(t *testing.T) {
	if err := copyFile("/nonexistent/src-xyz", "/tmp/dst-xyz"); err == nil {
		t.Error("源不存在应报错")
	}
}

// TestCopyFileSuccess 复制成功且内容一致。
func TestCopyFileSuccess(t *testing.T) {
	src := t.TempDir() + "/src"
	dst := t.TempDir() + "/dst"
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dst); err != nil {
		t.Fatalf("copyFile 失败: %v", err)
	}
	b, _ := os.ReadFile(dst)
	if string(b) != "hello" {
		t.Errorf("内容不一致: %q", b)
	}
}

// TestRestoreDBMissingBackup restoreDB 备份不存在 → 报错。
func TestRestoreDBMissingBackup(t *testing.T) {
	if err := restoreDB("/nonexistent/backup-xyz", t.TempDir()+"/db"); err == nil {
		t.Error("备份不存在应报错")
	}
}
