package server

// LoadHealth 坏 JSON / 无文件 / nil entry 补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadHealthBadJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	_ = os.WriteFile(path, []byte(`bad`), 0o600)
	g, _ := newGateway(t)
	g.SetHealthPath(path)
	g.LoadHealth() // 坏 JSON → 忽略，不 panic
	g.mu.Lock()
	n := len(g.health)
	g.mu.Unlock()
	if n != 0 {
		t.Errorf("坏 JSON 应空健康, got %d", n)
	}
}

func TestLoadHealthNoFile(t *testing.T) {
	g, _ := newGateway(t)
	g.SetHealthPath(filepath.Join(t.TempDir(), "nope.json"))
	g.LoadHealth() // 无文件 → 正常返回
	g.mu.Lock()
	n := len(g.health)
	g.mu.Unlock()
	if n != 0 {
		t.Errorf("无文件应空健康, got %d", n)
	}
}

func TestLoadHealthNilEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	_ = os.WriteFile(path, []byte(`{"x-1":null}`), 0o600)
	g, _ := newGateway(t)
	g.SetHealthPath(path)
	g.LoadHealth() // nil entry → skip
	g.mu.Lock()
	h := g.health["x-1"]
	g.mu.Unlock()
	if h != nil {
		t.Errorf("nil entry 应跳过")
	}
}
