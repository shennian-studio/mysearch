package searchlib

import (
	"path/filepath"
	"testing"
)

// 去重对索引是零操作：删掉的每一行都有一个同 content_hash 的幸存行，
// 而索引文档 ID 就是 content_hash，所以索引里根本不该有任何变化。
// 这条用例锁定"去重不需要重建索引"这个结论。
func TestDedupTouchesZeroIndexDocs(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// 3 个不同内容，其中 2 个各重复一次 → 5 行 / 3 个 hash
	mk := func(title string) Item {
		return Item{ContentHash: ContentHash(title, "u/"+title, "snip-"+title),
			Title: title, URL: "u/" + title, Snippet: "snip-" + title, CiteProvider: "t"}
	}
	for _, x := range []string{"甲", "甲", "乙", "乙", "丙"} {
		if err := s.Import(mk(x)); err != nil {
			t.Fatal(err)
		}
	}
	rows0, _ := s.Stats()
	docs0, _ := s.index.DocCount()
	t.Logf("去重前: 行=%d 索引文档=%d", rows0, docs0)

	n, err := s.Dedup()
	if err != nil {
		t.Fatal(err)
	}
	rows1, _ := s.Stats()
	docs1, _ := s.index.DocCount()
	t.Logf("去重后: 删 %d 行 → 行=%d 索引文档=%d", n, rows1, docs1)

	if rows1 != 3 {
		t.Fatalf("行数=%d want 3", rows1)
	}
	if docs1 != docs0 {
		t.Fatalf("索引文档数从 %d 变成 %d —— 去重不该动索引", docs0, docs1)
	}
	// 三个内容都还搜得到
	for _, q := range []string{"甲", "乙", "丙"} {
		got, _ := s.Search(q, 5)
		if len(got) == 0 {
			t.Fatalf("去重后搜不到 %q", q)
		}
	}
}
