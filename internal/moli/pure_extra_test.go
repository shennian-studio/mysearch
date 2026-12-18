package moli

// caPool / OriginOf / hostOf：纯函数补测。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCaPool(t *testing.T) {
	if caPool("") != nil {
		t.Error("空路径应返回 nil")
	}
	if caPool("/nonexistent/ca-xyz.pem") != nil {
		t.Error("不存在路径应返回 nil")
	}
	// 无效 PEM → nil
	bad := filepath.Join(t.TempDir(), "bad.pem")
	if err := os.WriteFile(bad, []byte("not a pem"), 0o644); err != nil {
		t.Fatal(err)
	}
	if caPool(bad) != nil {
		t.Error("无效 PEM 应返回 nil")
	}
}
