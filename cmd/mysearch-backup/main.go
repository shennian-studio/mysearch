// Command mysearch-backup 备份/恢复 mysearch 记忆库（SQLite + WAL 一致性快照）。
//
// 用法：
//
//	mysearch-backup -db search_lib.db -out backups/search_lib-2026-01-01.db   # 备份
//	mysearch-backup -db search_lib.db -out backups/search_lib-2026-01-01.db -verify  # 备份并校验
//	mysearch-backup -restore backups/search_lib-2026-01-01.db -db search_lib.db  # 恢复
//
// 为什么不用 cp：SQLite 开了 WAL，直接复制主库文件会丢掉还在 WAL 里的数据
// （实测本项目 WAL 可比主库大一个数量级）。这里用 VACUUM INTO 生成一致性快照。
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"mysearch/internal/backup"
)

func main() {
	dbPath := flag.String("db", "search_lib.db", "数据库路径（默认与 config.json 同目录的 search_lib.db）")
	out := flag.String("out", "", "备份输出路径")
	restore := flag.String("restore", "", "从该备份恢复")
	verify := flag.Bool("verify", false, "备份后校验（行数 + 可读性）")
	keep := flag.Int("keep", 0, "保留最近 N 份备份（0=不清理）")
	flag.Parse()

	switch {
	case *restore != "":
		if err := restoreDB(*restore, *dbPath); err != nil {
			fmt.Fprintf(os.Stderr, "恢复失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("已恢复: %s -> %s\n", *restore, *dbPath)
	case *out != "":
		if err := backup.Backup(*dbPath, *out, *keep, *verify); err != nil {
			fmt.Fprintf(os.Stderr, "备份失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("已备份: %s -> %s\n", *dbPath, *out)
	default:
		fmt.Fprintln(os.Stderr, "需要 -out（备份）或 -restore（恢复）")
		os.Exit(2)
	}
}

// restoreDB 从备份恢复（先备份当前库，再替换）。
func restoreDB(backupPath, dbPath string) error {
	if _, err := os.Stat(backupPath); err != nil {
		return fmt.Errorf("备份文件不存在: %w", err)
	}
	// 当前库先留一份带时间戳的副本，恢复错了还能回头
	if _, err := os.Stat(dbPath); err == nil {
		stamp := time.Now().Format("20060102-150405")
		safe := fmt.Sprintf("%s.pre-restore-%s", dbPath, stamp)
		if err := copyFile(dbPath, safe); err != nil {
			return fmt.Errorf("保存当前库副本失败: %w", err)
		}
		fmt.Printf("  当前库已另存: %s\n", safe)
	}
	// 删掉旧的 WAL/SHM（它们属于旧库）
	_ = os.Remove(dbPath + "-wal")
	_ = os.Remove(dbPath + "-shm")
	return copyFile(backupPath, dbPath)
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}
