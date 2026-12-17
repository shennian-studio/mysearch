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
	return FetchHTMLOpts(bin, rawURL, Opts{Wait: wait, Timeout: timeout})
}

// Opts moli fetch 可选参数
type Opts struct {
	Wait    time.Duration // 页面等待（domcontentloaded）
	Timeout time.Duration // 整体超时兜底
	// Proxy 代理 URL（如 http://127.0.0.1:10090），传给 --http-proxy；空则不走代理直连。
	// 境外被封站可走 echproxy 出口节点（DoH + ECH）。
	Proxy string
	// CACert 本地 CA 路径，传给 --ca-cert；空则用系统信任根。
	// 与 Proxy 连用时，moli 会信任 echproxy 的本地 CA（TLS 终结）。
	CACert string
	// WaitScript / WaitSelector 等待条件（priv.au PoW 等需等 JS 跑完才出结果）
	WaitScript   string
	WaitSelector string
	// Header 额外请求头（moli -H/--header），如 "Cookie: xxx"
	// 用于过完 Anubis 挑战后带 cookie 重取结果。
	Header []string
	// Mode 强制抓取通道：""（用全局分流）| "cli"（CLI 一次性 fetch）| "cdp"（常驻 serve）。
	// 通常无需设置：走代理的请求自动 CLI，直连请求自动按全局 mode。
	Mode string
}

// buildArgs 构造 moli fetch 的命令行参数（抽出便于测试）
func buildArgs(rawURL string, o Opts) []string {
	args := []string{"fetch", "--dump", "html"}
	args = append(args, buildCommonArgs(o)...)
	args = append(args, rawURL)
	return args
}

// buildCommonArgs 构造 dump 格式无关的公共参数（代理/证书/等待条件/请求头）。
func buildCommonArgs(o Opts) []string {
	var args []string
	if o.Proxy != "" {
		args = append(args, "--http-proxy", o.Proxy)
	}
	if o.CACert != "" {
		args = append(args, "--ca-cert", o.CACert)
	}
	for _, h := range o.Header {
		if h != "" {
			args = append(args, "--header", h)
		}
	}
	if o.WaitSelector != "" {
		args = append(args, "--wait-selector", o.WaitSelector)
	} else if o.WaitScript != "" {
		args = append(args, "--wait-script", o.WaitScript)
	} else {
		args = append(args, "--wait", "domcontentloaded")
	}
	return args
}

// FetchHTMLOpts 用 moli CLI 按 Opts 抓取 rawURL 渲染后 HTML
func FetchHTMLOpts(bin, rawURL string, o Opts) (string, error) {
	// 全局并发上限：防止大并发时 moli 进程内存尖峰（docs/moli调研结论-自用定位.md）
	acquire()
	defer release()

	if strings.TrimSpace(bin) == "" {
		bin = "moli"
	}
	wait := o.Wait
	if wait <= 0 {
		wait = 10 * time.Second
	}
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+wait)
	defer cancel()
	args := buildArgs(rawURL, o)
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
