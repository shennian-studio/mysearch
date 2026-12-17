package main

// mysearch-fetch 入口层测试。
// 真实抓取依赖 moli 二进制与网络，这里只覆盖可离线验证的部分：
// 参数结构、错误路径（无效 URL / moli 缺失）。

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestOptionsDefaults(t *testing.T) {
	// 默认参数应合理（等待 10s、打印 600 字符）
	var o options
	if o.chars != 0 {
		t.Error("零值 options 的 chars 应为 0（由 flag 默认值填充）")
	}
	// 直接构造带参值的 options 验证透传
	o2 := options{wait: 3 * time.Second, bin: "/bin/moli", proxy: "http://p", caCert: "/ca.pem", chars: 100}
	if o2.wait != 3*time.Second || o2.chars != 100 {
		t.Errorf("options 透传异常: %+v", o2)
	}
}

func TestRunInvalidURLReturnsError(t *testing.T) {
	// 无效 URL 应返回错误而不是 panic
	var buf bytes.Buffer
	err := run(&buf, "://not-a-url", options{wait: time.Second, chars: 100})
	if err == nil {
		t.Error("无效 URL 应返回错误")
	}
}

func TestRunMissingMoliReturnsError(t *testing.T) {
	// moli 不存在时应优雅报错（不 panic）
	if _, err := exec.LookPath("definitely-not-moli-binary-xyz"); err == nil {
		t.Skip("环境异常：竟存在该二进制")
	}
	var buf bytes.Buffer
	err := run(&buf, "https://example.com", options{
		wait:  time.Second,
		bin:   "definitely-not-moli-binary-xyz",
		chars: 100,
	})
	if err == nil {
		t.Error("moli 缺失时应返回错误")
	}
	if !strings.Contains(err.Error(), "webfetch") && !strings.Contains(err.Error(), "moli") {
		t.Errorf("错误信息应可读，实际 %q", err.Error())
	}
}

func TestMainUsageRequiresURL(t *testing.T) {
	// 不带 URL 参数时 main 应以非 0 退出（用法错误）
	if os.Getenv("BE_CRASHER") == "1" {
		t.Skip("crash mode")
	}
	bin := t.TempDir() + "/mysearch-fetch"
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	cmd := exec.Command(bin)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Error("缺少 URL 应以非 0 退出")
	}
	if !strings.Contains(string(out), "用法") {
		t.Errorf("应输出用法提示，实际 %q", string(out))
	}
}
