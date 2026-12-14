// Package webfetch 提供"按需抓正文"能力：moli 渲染抓 HTML → 提取正文 → 返回。
//
// 设计边界：**只抓不存**。正文不入库、不写盘、不进搜索库；调用方拿到即用即弃。
// 搜索库（searchlib）继续只存轻量 snippet，全文靠本工具实时取。
package webfetch

import (
	"fmt"
	"strings"
	"time"

	"mysearch/internal/fetch"
	"mysearch/internal/moli"
)

// Result 一次抓取的结果。正文不落地，只在这里返回给调用方。
type Result struct {
	URL     string `json:"url"`
	Title   string `json:"title"`
	Text    string `json:"text"`
	HTMLLen int    `json:"html_len"`
	TextLen int    `json:"text_len"`
}

// Extract 用 moli 抓渲染后 HTML 并提取正文（不持久化）。
// bin 为空时用 PATH 的 moli；wait<=0 用 10s；timeout<=0 用 90s。
func Extract(bin, rawURL string, o moli.Opts) (Result, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return Result{}, fmt.Errorf("webfetch: url 为空")
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}
	if o.Timeout <= 0 {
		o.Timeout = 90 * time.Second
	}
	html, err := moli.FetchHTMLOpts(bin, rawURL, o)
	if err != nil {
		return Result{}, fmt.Errorf("webfetch 抓取失败: %w", err)
	}
	return ExtractHTML(html, rawURL), nil
}

// ExtractHTML 纯提取：已有 HTML（测试或调用方自取）时直接转正文结果。
func ExtractHTML(html, rawURL string) Result {
	title := fetch.ExtractTitle(html)
	text := fetch.ExtractText(html)
	return Result{
		URL:     rawURL,
		Title:   title,
		Text:    text,
		HTMLLen: len(html),
		TextLen: len([]rune(text)),
	}
}
