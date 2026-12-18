package server

// flushHealth WriteFile err（只读路径）补测。

import (
	"testing"
)

func TestFlushHealthWriteErr(t *testing.T) {
	g, _ := newGateway(t)
	g.healthPath = "/proc/mysearch-health.json" // 只读 → WriteFile err
	g.healthDirty.Store(true)
	g.flushHealth()
	if g.healthDirty.Load() {
		t.Error("写失败后 dirty 应清")
	}
}
