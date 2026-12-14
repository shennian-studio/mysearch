// Package backup 提供 SQLite 一致性备份（VACUUM INTO，自动包含 WAL 数据）。
// 供 mysearch 主进程定时调用，以及 mysearch-backup CLI 复用。
package backup

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite" // 纯 Go SQLite（无 CGO）
)

// Backup 执行一次一致性快照，并按 keep 保留最近 N 份。
// out 为目标文件路径（带时间戳，由调用方生成）。verify 为备份后校验。
func Backup(dbPath, out string, keep int, verify bool) error {
	if _, err := os.Stat(dbPath); err != nil {
		return fmt.Errorf("数据库不存在: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	_ = os.Remove(out) // VACUUM INTO 要求目标不存在

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		return err
	}
	if _, err := db.Exec(`VACUUM INTO ?`, out); err != nil {
		return fmt.Errorf("VACUUM INTO: %w", err)
	}
	if verify {
		if err := verifyDB(out); err != nil {
			_ = os.Remove(out)
			return err
		}
	}
	if keep > 0 {
		if err := pruneBackups(filepath.Dir(out), keep); err != nil {
			fmt.Fprintf(os.Stderr, "清理旧备份: %v\n", err)
		}
	}
	return nil
}

// verifyDB 打开备份并检查 search_lib 表可读。
func verifyDB(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM search_lib`).Scan(&n); err != nil {
		return fmt.Errorf("校验失败（读不到 search_lib 表）: %w", err)
	}
	return nil
}

// pruneBackups 保留最近 N 份（按文件名字典序，即时间序）。
func pruneBackups(dir string, keep int) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var files []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".db") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if len(files) <= keep {
		return nil
	}
	for i := 0; i < len(files)-keep; i++ {
		p := filepath.Join(dir, files[i])
		if err := os.Remove(p); err != nil {
			return err
		}
		fmt.Printf("  清理旧备份: %s\n", p)
	}
	return nil
}
