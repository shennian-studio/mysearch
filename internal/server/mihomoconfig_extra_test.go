package server

// readMihomoConfig 文件逻辑补测（localListening 走真实网络，不测）。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadMihomoConfig(t *testing.T) {
	dir := t.TempDir()
	// 合法 yaml
	p := filepath.Join(dir, "config.yaml")
	_ = os.WriteFile(p, []byte("mixed-port: 7890\n"), 0o644)
	b, err := readMihomoConfig(p)
	if err != nil || len(b) == 0 {
		t.Fatalf("合法 yaml 应成功: %v", err)
	}
	// 错误扩展名
	if _, err := readMihomoConfig(filepath.Join(dir, "config.txt")); err == nil {
		t.Error("txt 应报错")
	}
	// 空路径
	if _, err := readMihomoConfig(""); err == nil {
		t.Error("空路径应报错")
	}
	// 不存在文件
	if _, err := readMihomoConfig(filepath.Join(dir, "nope.yaml")); err == nil {
		t.Error("不存在应报错")
	}
	// >4MB
	big := filepath.Join(dir, "big.yaml")
	_ = os.WriteFile(big, make([]byte, 5<<20), 0o644)
	if _, err := readMihomoConfig(big); err == nil {
		t.Error(">4MB 应报错")
	}
}
