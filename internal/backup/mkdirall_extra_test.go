package backup

// Backup MkdirAll err（只读目录）补测。

import (
	"testing"
)

func TestBackupMkdirAllErr(t *testing.T) {
	dbPath := setupDB(t)
	// /proc 只读 → MkdirAll 失败 → err
	if err := Backup(dbPath, "/proc/mysearch-bk/x.db", 0, false); err == nil {
		t.Error("只读目录应报错")
	}
}
