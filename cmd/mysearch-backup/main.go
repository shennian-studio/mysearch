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
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"mysearch/internal/backup"
)

// options 备份参数（与命令行 flag 一一对应，便于测试）。
type options struct {
	dbPath  string
	out     string
	restore string
	verify  bool
	keep    int
}

func main() {
	var o options
	flag.StringVar(&o.dbPath, "db", "search_lib.db", "数据库路径（默认与 config.json 同目录的 search_lib.db）")
	flag.StringVar(&o.out, "out", "", "备份输出路径")
	flag.StringVar(&o.restore, "restore", "", "从该备份恢复")
	flag.BoolVar(&o.verify, "verify", false, "备份后校验（行数 + 可读性）")
	flag.IntVar(&o.keep, "keep", 0, "保留最近 N 份备份（0=不清理）")
	flag.Parse()

	if err := run(os.Stdout, o); err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprintln(os.Stderr, "需要 -out（备份）或 -restore（恢复）")
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// errUsage 表示用法错误（退出码 2）。
var errUsage = errors.New("usage")

// run 执行备份或恢复（可测）。
func run(w io.Writer, o options) error {
	switch {
	case o.restore != "":
		if err := restoreDB(o.restore, o.dbPath); err != nil {
			return fmt.Errorf("恢复失败: %w", err)
		}
		fmt.Fprintf(w, "已恢复: %s -> %s\n", o.restore, o.dbPath)
	case o.out != "":
		if err := backup.Backup(o.dbPath, o.out, o.keep, o.verify); err != nil {
			return fmt.Errorf("备份失败: %w", err)
		}
		fmt.Fprintf(w, "已备份: %s -> %s\n", o.dbPath, o.out)
	default:
		return errUsage
	}
	return nil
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
