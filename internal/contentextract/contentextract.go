// Package contentextract 用 Mozilla Readability 提取网页主内容。
//
// 独立封装（只依赖 codeberg.org/readeck/go-readability/v2），不耦合
// webfetch/fetch 的实现：调用方拿到清理后的主内容 HTML 自行做 markdown
// 转换与截断；OK=false 表示非文章页（无可读主内容），调用方应回退全文。
package contentextract

import (
	"net/url"
	"strings"

	readability "codeberg.org/readeck/go-readability/v2"
	"golang.org/x/net/html"
)

// Result 主内容提取结果。
type Result struct {
	// HTML 是 readability 清理后的主内容 HTML（已去掉广告/导航/按钮/脚本）。
	HTML string
	// Title 页面标题（readability 推断，可能比 <title> 更准）。
	Title string
	// OK=false 表示页面没有可读主内容（如纯导航首页、图片集），
	// 调用方应回退全文提取，而不是把空内容当结果。
	OK bool
}

// Extract 提取主内容。无网络、纯 HTML 处理；pageURL 用于解析相对链接。
// 空 HTML 或解析失败均返回 OK=false，绝不 panic。
func Extract(html, pageURL string) Result {
	if strings.TrimSpace(html) == "" {
		return Result{}
	}
	u, _ := url.Parse(pageURL) // 解析失败则传 nil，readability 能容忍
	art, err := readability.FromReader(strings.NewReader(html), u)
	if err != nil {
		return Result{} // 非文章页/不可读
	}
	var b strings.Builder
	if err := art.RenderHTML(&b); err != nil {
		return Result{}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return Result{}
	}
	// 链接密度兜底：readability 对纯导航/列表页（无正文）会把导航当
	// 可读内容返回，此时仍是"链接密集"（导航/链接列表），判为无主内容，
	// 让调用方回退全文。阈值 0.5 = 链接文本占比过半（readability linkDensity 思路）。
	if linkDensity(out) > 0.5 {
		return Result{}
	}
	return Result{
		HTML:  out,
		Title: strings.TrimSpace(art.Title()),
		OK:    true,
	}
}

// linkDensity 计算 HTML 里 <a> 链接文本占总文本比例（用 tokenizer 遍历）。
// 文章正文链接占比低；导航/链接列表接近 1。总文本为 0 时返回 0。
func linkDensity(src string) float64 {
	z := html.NewTokenizer(strings.NewReader(src))
	var total, link int
	inA := false
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken:
			if z.Token().Data == "a" {
				inA = true
			}
		case html.EndTagToken:
			if z.Token().Data == "a" {
				inA = false
			}
		case html.TextToken:
			n := len(strings.TrimSpace(z.Token().Data))
			total += n
			if inA {
				link += n
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(link) / float64(total)
}
