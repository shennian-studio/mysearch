package duckduckgomoli

// decodeRedirect / parseDDG 剩余分支补测。

import (
	"testing"
)

func TestDecodeRedirectBadUDDG(t *testing.T) {
	// uddg 存在但坏编码 → 回退原 href（&amp; 已替换）
	got := decodeRedirect("https://ddg.com/l/?uddg=%ZZ&a=1")
	if got != "https://ddg.com/l/?uddg=%ZZ&a=1" {
		t.Errorf("坏 uddg 应回退: %q", got)
	}
	// 无 uddg 但 // 开头 → 补 https:
	got = decodeRedirect("//example.com/path")
	if got != "https://example.com/path" {
		t.Errorf("协议相对应补 https: %q", got)
	}
}

func TestParseDDGSkipsEmpty(t *testing.T) {
	// 无 result__a 的块 → 0 条
	out := parseDDG(`<html><body><div class="result"></div></body></html>`, 10)
	if len(out.Results) != 0 {
		t.Errorf("空应 0 条，得 %d", len(out.Results))
	}
}
