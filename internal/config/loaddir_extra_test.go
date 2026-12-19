package config

// Load 目录路径（ReadFile err 非 NotExist）补测。

import (
	"testing"
)

func TestLoadDirErr(t *testing.T) {
	// 目录作为 path → ReadFile err（非 NotExist）
	if _, err := Load("/tmp"); err == nil {
		t.Error("目录路径应报错")
	}
}
