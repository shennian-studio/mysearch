package search

import (
	"encoding/base64"
	"html"
	"net/url"
	"regexp"
	"strings"
)

// Base64Decode 标准 base64 解码（Bing ck/a 链接用）
func Base64Decode(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }

var tagRe = regexp.MustCompile(`<[^>]+>`)
var wsRe = regexp.MustCompile(`\s+`)

// StripTags 去 HTML 标签 + 解码实体 + 压空白
func StripTags(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(wsRe.ReplaceAllString(s, " "))
}

// DisplayURL 展示用短地址：去协议/www/查询串
func DisplayURL(u string) string {
	if u == "" {
		return ""
	}
	s := u
	for _, p := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimPrefix(s, "www.")
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	return s
}

// MakeResult 构造统一 Result
func MakeResult(title, u, snippet, engine string, idx int) Result {
	return Result{
		Title:      strings.TrimSpace(title),
		URL:        u,
		DisplayURL: DisplayURL(u),
		Snippet:    strings.TrimSpace(snippet),
		Position:   idx + 1,
		Engine:     engine,
	}
}

// UnwrapGoogleURL google /url?q= 跳转解包
func UnwrapGoogleURL(u string) string {
	if u == "" {
		return u
	}
	parsed, err := url.Parse(u)
	if err == nil && (parsed.Path == "/url" || strings.HasSuffix(parsed.Host, "google.com") && parsed.Path == "/url") {
		if q := parsed.Query().Get("q"); q != "" {
			return q
		}
	}
	return u
}

// Deduplicate 按 URL 去重，保留最前
func Deduplicate(in []Result) []Result {
	seen := map[string]bool{}
	out := make([]Result, 0, len(in))
	for _, r := range in {
		k := r.URL
		if k == "" {
			k = r.Title
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		r.Position = len(out) + 1
		out = append(out, r)
	}
	return out
}
