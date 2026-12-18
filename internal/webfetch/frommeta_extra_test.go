package webfetch

// FromMeta FinalURL 空 + 截断补测。

import (
	"strings"
	"testing"

	"mysearch/internal/moli"
)

func TestFromMetaFinalURLFallback(t *testing.T) {
	meta := moli.FetchMeta{Status: 200, HTML: `<html><head><title>t</title></head><body>hello</body></html>`}
	r := FromMeta("https://req.com/x", meta)
	if r.FinalURL != "https://req.com/x" {
		t.Errorf("FinalURL 空应回 rawURL, got %q", r.FinalURL)
	}
}

func TestFromMetaTruncate(t *testing.T) {
	long := strings.Repeat("a", MaxOutputChars+100)
	meta := moli.FetchMeta{Status: 200, Title: "t", HTML: "<html><body><p>" + long + "</p></body></html>"}
	r := FromMeta("https://req.com/x", meta)
	if !r.Truncated {
		t.Error("超长应 truncated")
	}
	if len(r.Text) > MaxOutputChars+200 {
		t.Errorf("截断后仍过长: %d", len(r.Text))
	}
}
