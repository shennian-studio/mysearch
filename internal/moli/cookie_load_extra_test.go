package moli

// CookiePool.Load 非法 JSON + Save 坏目录补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCookiePoolLoadBadJSON(t *testing.T) {
	p := NewCookiePool()
	path := filepath.Join(t.TempDir(), "ck.json")
	_ = os.WriteFile(path, []byte(`bad`), 0o644)
	if err := p.Load(path); err == nil {
		t.Error("非法 JSON 应报错")
	}
}

func TestCookiePoolSaveBadDir(t *testing.T) {
	p := NewCookiePool()
	if err := p.Save("/nonexistent-dir/ck.json"); err == nil {
		t.Error("坏目录 Save 应报错")
	}
}
