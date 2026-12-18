package config

// Save 只读路径（WriteFile err）补测。

import (
	"testing"
)

func TestSaveReadOnlyErr(t *testing.T) {
	c := DefaultConfig()
	if err := c.Save("/proc/mysearch-cfg.json"); err == nil {
		t.Error("只读路径应报错")
	}
}
