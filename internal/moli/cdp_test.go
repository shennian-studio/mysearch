package moli

import (
	"testing"
	"time"
)

// TestCDPFetchLive 是 live 测试（需要 moli serve 运行）；-short 跳过。
func TestCDPFetchLive(t *testing.T) {
	if testing.Short() {
		t.Skip("short: skip live CDP test")
	}
	html, err := CDPFetch("http://127.0.0.1:9222",
		"https://www.baidu.com/s?wd=Qwen4", Opts{WaitSelector: ".result.c-container", Timeout: 25 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if len(html) < 10000 {
		t.Fatalf("html too small: %d", len(html))
	}
}
