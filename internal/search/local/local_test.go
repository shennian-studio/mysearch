package local

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"mysearch/internal/memory"
	"mysearch/internal/search"
)

func openStore(t *testing.T) *memory.Store {
	t.Helper()
	store, err := memory.Open(filepath.Join(t.TempDir(), "mem.db"))
	if err != nil {
		t.Fatalf("memory.Open: %v", err)
	}
	return store
}

func TestSearchHits(t *testing.T) {
	store := openStore(t)
	defer store.Close()
	payload, _ := json.Marshal(search.Outcome{
		Results:  []search.Result{{Title: "hello doc", URL: "http://x.example", Snippet: "s"}},
		Provider: "local", Query: "hello world",
	})
	// ByID 从 understanding 列解析 Outcome，故 understanding 参数传 Outcome JSON
	if err := store.Save("k1", "hello world", "test", string(payload), "raw-payload", 80); err != nil {
		t.Fatalf("Save: %v", err)
	}
	p := New(store)
	out, err := p.Search("hello", 5, search.Ctx{})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if out.Provider != "local" {
		t.Fatalf("provider 应 local, got %s", out.Provider)
	}
	if len(out.Results) != 1 || out.Results[0].Title != "hello doc" {
		t.Fatalf("结果不符: %+v", out.Results)
	}
}

func TestSearchNilStore(t *testing.T) {
	p := New(nil)
	if _, err := p.Search("x", 1, search.Ctx{}); err == nil {
		t.Fatal("nil store 应报错")
	}
}

func TestSearchNoResults(t *testing.T) {
	store := openStore(t)
	defer store.Close()
	p := New(store)
	if _, err := p.Search("no-such-token-xyz", 5, search.Ctx{}); err == nil {
		t.Fatal("无结果应报错")
	}
}
