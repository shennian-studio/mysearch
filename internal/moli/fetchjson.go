package moli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// FetchMeta moli `fetch --dump json` 的结构化输出。
// 一次调用同时拿到最终 URL / HTTP 状态 / 标题 / 响应头 / 渲染后 HTML。
type FetchMeta struct {
	FinalURL      string     `json:"final_url"`
	Status        int        `json:"status"`
	Title         string     `json:"title"`
	Headers       []Header   `json:"headers"`
	RedirectChain []Redirect `json:"redirect_chain"`
	HTML          string     `json:"html"`
}

// Header 一条响应头。
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Redirect 一次重定向。
type Redirect struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Status int    `json:"status"`
}

// FetchJSON 用 moli 抓取 rawURL 并解析结构化元信息（渲染后 HTML 也在里面）。
// bin 为空时用 PATH 的 moli；timeout<=0 用 60s。
func FetchJSON(bin, rawURL string, o Opts) (FetchMeta, error) {
	if strings.TrimSpace(bin) == "" {
		bin = "moli"
	}
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	wait := o.Wait
	if wait <= 0 {
		wait = 10 * time.Second
	}

	acquire()
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), timeout+wait)
	defer cancel()

	args := buildArgsJSON(rawURL, o)
	cmd := exec.CommandContext(ctx, bin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return FetchMeta{}, fmt.Errorf("moli fetch timeout (%s): %s", timeout, rawURL)
		}
		return FetchMeta{}, fmt.Errorf("moli fetch: %v: %s", err, strings.TrimSpace(errb.String()))
	}

	var meta FetchMeta
	if err := json.Unmarshal(out.Bytes(), &meta); err != nil {
		return FetchMeta{}, fmt.Errorf("moli fetch json 解析失败: %w", err)
	}
	return meta, nil
}

// buildArgsJSON 构造 `fetch --dump json` 的参数（与 buildArgs 同构，只是 dump 格式不同）。
func buildArgsJSON(rawURL string, o Opts) []string {
	args := []string{"fetch", "--dump", "json"}
	args = append(args, buildCommonArgs(o)...)
	args = append(args, rawURL)
	return args
}
