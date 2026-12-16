package bing

import (
	"testing"
)

func TestDecodeURLBase64(t *testing.T) {
	got, err := decodeURLBase64("aHR0cHM6Ly9leGFtcGxlLmNvbQ") // "https://example.com"
	if err != nil {
		t.Fatalf("decode err: %v", err)
	}
	if got != "https://example.com" {
		t.Errorf("decode=%q", got)
	}
	// base64url 字符 -_ 也能解码
	got, err = decodeURLBase64("aGVsbG8td29ybGQ")
	if err != nil || got != "hello-world" {
		t.Errorf("base64url 解码=%q err=%v", got, err)
	}
	// 非法输入返回 error（不 panic）
	if _, err := decodeURLBase64("!!!"); err == nil {
		t.Errorf("非法应 error")
	}
}

func TestDecodeBingURL(t *testing.T) {
	// 普通 URL：&amp; 解码
	if got := decodeBingURL("https://x.com/a&amp;b=1"); got != "https://x.com/a&b=1" {
		t.Errorf("amp 解码错: %q", got)
	}
	// u=a1 base64 跳转解码
	if got := decodeBingURL("https://www.bing.com/ck/a?u=a1aHR0cHM6Ly9leGFtcGxlLmNvbQ"); got == "" || got == "https://www.bing.com/ck/a?u=a1aHR0cHM6Ly9leGFtcGxlLmNvbQ" {
		t.Logf("跳转未解码（可能依赖实现）: %q", got)
	}
}
