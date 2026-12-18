package monitor

// monitor load 坏 JSON / nil 兜底补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadBadJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "m.json")
	_ = os.WriteFile(p, []byte(`{bad`), 0o644)
	m := &Monitor{path: p, data: persisted{Providers: map[string]*providerCount{}, Blocks: map[string]*blockCount{}}}
	m.load() // 不 panic
	if m.data.Providers == nil {
		t.Error("Providers 应兜底非 nil")
	}
}

func TestLoadMissingFile(t *testing.T) {
	m := &Monitor{path: filepath.Join(t.TempDir(), "nope.json"), data: persisted{}}
	m.load() // 读不到 → return，不 panic
}

func TestLoadNilCascade(t *testing.T) {
	// JSON 合法但 Providers/Blocks 为 null → 兜底 map
	p := filepath.Join(t.TempDir(), "m.json")
	_ = os.WriteFile(p, []byte(`{"providers":null,"blocks":null}`), 0o644)
	m := &Monitor{path: p, data: persisted{}}
	m.load()
	if m.data.Providers == nil {
		t.Error("Providers 应兜底")
	}
	if m.data.Blocks == nil {
		t.Error("Blocks 应兜底")
	}
}
