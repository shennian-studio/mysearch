package searchlib

// pathDir / initSQLite 直接补测。

import (
	"path/filepath"
	"testing"
)

func TestPathDir(t *testing.T) {
	if got := pathDir("a/b/c.db"); got != "a/b/" {
		t.Errorf("带路径应 a/b/, got %q", got)
	}
	if got := pathDir("c.db"); got != "" {
		t.Errorf("无路径应空, got %q", got)
	}
	if got := pathDir("/c.db"); got != "/" {
		t.Errorf("根路径应 /, got %q", got)
	}
	if got := pathDir(""); got != "" {
		t.Errorf("空应空, got %q", got)
	}
}

func TestInitSQLiteCreatesTable(t *testing.T) {
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer st.db.Close()
	// 表存在
	var n int
	if err := st.db.QueryRow("SELECT count(*) FROM search_lib").Scan(&n); err != nil {
		t.Fatalf("search_lib 表不可读: %v", err)
	}
	if got := st.JournalMode(); got == "" {
		t.Errorf("journal mode 应非空")
	}
}
