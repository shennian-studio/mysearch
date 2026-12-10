package moli

// CLI 一次性抓取路径：moli fetch 进程跑完即退，无常驻服务。
// 与 CDP serve 并行可选；内存成本 = 并发数 × ~85MB，用完即还（见 docs/moli调研结论-自用定位.md）。

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// BinVersion 运行 moli --version，返回版本字符串。bin 空时用 PATH 的 moli。
func BinVersion(bin string) (string, error) {
	if strings.TrimSpace(bin) == "" {
		bin = "moli"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// FetchHTML 用 moli CLI 抓取 rawURL 渲染后 HTML。
// bin 为空时用 "moli"（走 PATH）；wait 为页面加载等待；timeout 为整体超时兜底。
func FetchHTML(bin, rawURL string, wait, timeout time.Duration) (string, error) {
	if strings.TrimSpace(bin) == "" {
		bin = "moli"
	}
	if wait <= 0 {
		wait = 10 * time.Second
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+wait)
	defer cancel()
	args := []string{"fetch", "--dump", "html", "--wait", "domcontentloaded", rawURL}
	cmd := exec.CommandContext(ctx, bin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("moli fetch timeout (%s): %s", timeout, rawURL)
		}
		return "", fmt.Errorf("moli fetch: %v: %s", err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}
