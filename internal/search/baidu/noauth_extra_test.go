package baidu

// Provider getter 补测。

import "testing"

func TestProviderNoAuth(t *testing.T) {
	p := New()
	if !p.NoAuth() {
		t.Error("NoAuth 应为 true")
	}
	if p.ID() != "baidu-moli" {
		t.Errorf("ID: %q", p.ID())
	}
}
