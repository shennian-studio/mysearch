// Package fetch 提供"渲染后 HTML → 正文"的提取工具。
// 与 moli 抓取配合：moli 返回渲染后的 HTML，这里去掉 script/style/导航等，
// 取正文文本并压缩空白。不引入第三方 readability，先做轻量版。
package fetch

import (
	"strings"

	"golang.org/x/net/html"
)

// skipTags 这些标签内的文本不算正文。
var skipTags = map[string]bool{
	"script": true, "style": true, "noscript": true, "iframe": true,
	"nav": true, "footer": true, "header": true, "aside": true,
	"svg": true, "template": true, "form": true,
}

// blockTags 这些标签是块级，换行前追加换行。
var blockTags = map[string]bool{
	"p": true, "div": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "li": true, "tr": true,
	"section": true, "article": true, "blockquote": true, "pre": true,
}

// ExtractText 从 HTML 提取正文文本，压缩空白，去掉空行。
func ExtractText(src string) string {
	z := html.NewTokenizer(strings.NewReader(src))
	var b strings.Builder
	skipDepth := 0
	pre := false
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken:
			tok := z.Token()
			name := strings.ToLower(tok.Data)
			if name == "pre" {
				pre = true
			}
			if skipTags[name] {
				skipDepth++
			}
			if blockTags[name] {
				b.WriteByte('\n')
			}
		case html.EndTagToken:
			tok := z.Token()
			name := strings.ToLower(tok.Data)
			if skipTags[name] && skipDepth > 0 {
				skipDepth--
			}
			if name == "pre" {
				pre = false
			}
			if blockTags[name] {
				b.WriteByte('\n')
			}
		case html.TextToken:
			if skipDepth > 0 {
				continue
			}
			txt := z.Token().Data
			if pre {
				b.WriteString(txt)
			} else {
				b.WriteString(strings.ReplaceAll(txt, "\u00a0", " "))
			}
		}
	}
	return clean(b.String())
}

// ExtractTitle 从 HTML 取 <title> 文本。
func ExtractTitle(src string) string {
	z := html.NewTokenizer(strings.NewReader(src))
	inTitle := false
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken, html.EndTagToken:
			name := strings.ToLower(z.Token().Data)
			if tt == html.StartTagToken && name == "title" {
				inTitle = true
			} else if tt == html.EndTagToken && name == "title" {
				inTitle = false
			}
		case html.TextToken:
			if inTitle {
				return strings.TrimSpace(z.Token().Data)
			}
		}
	}
	return ""
}

// clean 压缩空白：合并连续空白为单个空格，去空行。
func clean(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		switch r {
		case ' ', '\t', '\r':
			if !space {
				b.WriteByte(' ')
				space = true
			}
		case '\n':
			// 保留块级换行；合并连续换行为一个
			b.WriteByte('\n')
			space = false
		default:
			b.WriteRune(r)
			space = false
		}
	}
	// 去每行首尾空格 + 去空行
	lines := strings.Split(b.String(), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
