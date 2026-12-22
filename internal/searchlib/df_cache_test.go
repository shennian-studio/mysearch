package searchlib

import (
	"os"
	"path/filepath"
	"testing"
)

// newStoreAt 在指定路径打开库（用于模拟重启：同一 dbPath 反复打开）。
func newStoreAt(t *testing.T, dbPath string) *Store {
	t.Helper()
	s, err := New(dbPath)
	if err != nil {
		t.Fatalf("New(%s): %v", dbPath, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// importOne 导入一条标题/摘要固定可控的条目。
func importOne(t *testing.T, s *Store, title, snippet, url string) {
	t.Helper()
	it := Item{
		ContentHash:  ContentHash(title, url, snippet),
		Title:        title,
		URL:          url,
		Snippet:      snippet,
		CiteProvider: "test",
	}
	if err := s.Import(it); err != nil {
		t.Fatalf("Import: %v", err)
	}
}

// TestDFCacheLoadedOnReopen：建表落盘后重开，词频表应直接从缓存加载（df 非空），
// 而不是留空等待首次查询时重建。
func TestDFCacheLoadedOnReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a := newStoreAt(t, path)
	importOne(t, a, "mihomo clash", "proxy client", "https://a.example/1")
	if got := a.DF("mihomo"); got != 1 {
		t.Fatalf("DF(mihomo) before reopen = %d, want 1", got)
	}
	if _, err := os.Stat(path + ".df.json"); err != nil {
		t.Fatalf("df cache file not written: %v", err)
	}
	_ = a.Close()

	b := newStoreAt(t, path)
	if b.df == nil {
		t.Fatal("df table not loaded from cache on reopen (nil → would rebuild)")
	}
	if got := b.DF("mihomo"); got != 1 {
		t.Fatalf("DF(mihomo) after reopen = %d, want 1", got)
	}
}

// TestDFCacheIncrementalAppend：缓存之后新增的行，重开时应只对这些行补分词，
// 新词能被看到、旧词计数不变。
func TestDFCacheIncrementalAppend(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a := newStoreAt(t, path)
	importOne(t, a, "alpha topic", "shared snippet", "https://a.example/1")
	if got := a.DF("alpha"); got != 1 {
		t.Fatalf("DF(alpha) = %d, want 1", got)
	}
	_ = a.Close() // 缓存记录 Count=1, MaxID=1

	// 进程停机期间新增一条（模拟另一个写入方/上次运行尾部写入）
	b := newStoreAt(t, path)
	if b.df == nil {
		t.Fatal("cache should load before appending")
	}
	importOne(t, b, "beta topic", "shared snippet", "https://a.example/2")
	_ = b.Close() // 缓存未推进（仍是 Count=1）

	c := newStoreAt(t, path)
	if c.df == nil {
		t.Fatal("df table not loaded from cache")
	}
	if got := c.DF("alpha"); got != 1 {
		t.Fatalf("DF(alpha) after append = %d, want 1", got)
	}
	if got := c.DF("beta"); got != 1 {
		t.Fatalf("DF(beta) after append = %d, want 1 (incremental catch-up missed)", got)
	}
	// shared 出现在两条内容里
	if got := c.DF("shared"); got != 2 {
		t.Fatalf("DF(shared) = %d, want 2", got)
	}
	// 增量补齐后缓存已推进到最新；再重启一次不得重复统计（df 会翻倍）
	_ = c.Close()
	d := newStoreAt(t, path)
	if d.df == nil {
		t.Fatal("df table not loaded from cache on second reopen")
	}
	if got := d.DF("shared"); got != 2 {
		t.Fatalf("DF(shared) after second reopen = %d, want 2 (double-counted)", got)
	}
	if got := d.DF("beta"); got != 1 {
		t.Fatalf("DF(beta) after second reopen = %d, want 1", got)
	}
}

// TestDFCacheAfterDelete：删除后词频表必须立刻正确，且缓存随之更新。
// 删除走增量扣减（applyDFDelta），不整表作废；扣减后的 Count 落盘，
// 重开时行数能对上，不必全量重算。被删内容的词不能残留在表里。
func TestDFCacheAfterDelete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a := newStoreAt(t, path)
	importOne(t, a, "keepme word", "body one", "https://a.example/1")
	importOne(t, a, "deleteme word", "body two", "https://a.example/2")
	if got := a.DF("deleteme"); got != 1 {
		t.Fatalf("DF(deleteme) = %d, want 1", got)
	}
	// 强制落盘当前状态（Count=2, MaxID=2）
	a.dfMu.Lock()
	n, maxID, err := a.dfCounts()
	a.dfMu.Unlock()
	if err != nil {
		t.Fatalf("dfCounts: %v", err)
	}
	a.saveDFCache(a.df, maxID, n)
	_ = a.Close()

	b := newStoreAt(t, path)
	if err := b.DeleteByHash(ContentHash("deleteme word", "https://a.example/2", "body two")); err != nil {
		t.Fatalf("DeleteByHash: %v", err)
	}
	_ = b.Close()

	// 重开：缓存 Count 已随删除下调到 1，与库一致 → 直接加载，无需重算
	c := newStoreAt(t, path)
	if got := c.DF("deleteme"); got != 0 {
		t.Fatalf("DF(deleteme) after delete = %d, want 0 (stale cache reused)", got)
	}
	if got := c.DF("keepme"); got != 1 {
		t.Fatalf("DF(keepme) = %d, want 1", got)
	}
}

// TestDFCacheVersionMismatch：格式版本不符时丢弃缓存并重建。
func TestDFCacheVersionMismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a := newStoreAt(t, path)
	importOne(t, a, "gamma word", "body", "https://a.example/1")
	_ = a.Close()

	bad := `{"version":9999,"max_id":1,"count":1,"df":{"stale":7}}`
	if err := os.WriteFile(path+".df.json", []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}

	b := newStoreAt(t, path)
	if b.df != nil {
		t.Fatal("df table should not be loaded from a version-mismatched cache")
	}
	if got := b.DF("stale"); got != 0 {
		t.Fatalf("DF(stale) = %d, want 0", got)
	}
	if got := b.DF("gamma"); got != 1 {
		t.Fatalf("DF(gamma) = %d, want 1", got)
	}
}

// TestDFCacheCorruptFileIgnored：缓存文件损坏不应影响可用性，退回重建。
func TestDFCacheCorruptFileIgnored(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a := newStoreAt(t, path)
	importOne(t, a, "delta word", "body", "https://a.example/1")
	_ = a.Close()

	if err := os.WriteFile(path+".df.json", []byte("not json at all"), 0o644); err != nil {
		t.Fatal(err)
	}

	b := newStoreAt(t, path) // 不应 panic
	if b.df != nil {
		t.Fatal("corrupt cache must not be loaded")
	}
	if got := b.DF("delta"); got != 1 {
		t.Fatalf("DF(delta) = %d, want 1", got)
	}
	// 重建后应把好的缓存写回去
	if _, err := os.Stat(path + ".df.json"); err != nil {
		t.Fatalf("cache not rewritten after rebuild: %v", err)
	}
}

// TestDFCacheNoTempFileLeft：落盘用临时文件+rename，不应残留 .tmp。
func TestDFCacheNoTempFileLeft(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.db")

	a := newStoreAt(t, path)
	importOne(t, a, "epsilon word", "body", "https://a.example/1")
	_ = a.DF("epsilon") // 触发构建与落盘
	_ = a.Close()

	if _, err := os.Stat(path + ".df.json.tmp"); err == nil {
		t.Fatal("temp cache file left behind")
	}
}
