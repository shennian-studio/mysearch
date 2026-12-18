package config

// Load 校验失败分支补测（配置合法 JSON 但校验失败 → err）。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadValidationError(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	// 合法 JSON 但 port 非法 → ValidateOrError 报错
	_ = os.WriteFile(p, []byte(`{"port":99999,"templates":{"bing":{"type":"api","kind":"api"}},"instances":[{"id":"b-1","template":"bing","enabled":true}]}`), 0o644)
	if _, err := Load(p); err == nil {
		t.Error("非法 port 应报错")
	}
}
