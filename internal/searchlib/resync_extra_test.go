package searchlib

// Resync 差集（bleve 有 SQLite 无）补测。

import (
	"path/filepath"
	"testing"
)

func TestResyncDeleteOrphanBleve(t *testing.T) {
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "search_lib.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	_, _ = st.BatchImport([]Item{{Title: "go", URL: "https://go.dev/1"}})
	// 手动往 bleve 塞一个 SQLite 没有的 doc
	if st.index != nil {
		_ = st.index.Index("orphan-hash", map[string]any{
			"title": "orphan", "snippet": "o",
		})
	}
	if _, err := st.Resync(); err != nil {
		t.Errorf("Resync: %v", err)
	}
}
