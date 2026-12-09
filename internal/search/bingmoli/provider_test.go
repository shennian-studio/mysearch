package bingmoli

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"mysearch/internal/search"
)

func moliUp(t *testing.T) bool {
	t.Helper()
	resp, err := http.Get("http://127.0.0.1:9222/json")
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		t.Skip("Moli CDP not reachable at http://127.0.0.1:9222")
	}
	resp.Body.Close()
	return true
}

func TestProviderSearch(t *testing.T) {
	moliUp(t)
	p := New()
	out, err := p.Search("golang regexp example", 5, search.Ctx{
		Ctx:       nil,
		Egress:    search.Egress{},
		APIKey:    "",
		Extra:     map[string]string{},
		TimeoutMs: 30000,
	})
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if out.Provider != "bing-moli" {
		t.Fatalf("unexpected provider: %s", out.Provider)
	}
	if len(out.Results) == 0 {
		t.Fatal("no results parsed")
	}
	t.Logf("Result count: %d", len(out.Results))
	for i, r := range out.Results {
		t.Logf("[%d] %s\n    %s\n    %s", i+1, r.Title, r.URL, minStr(r.Snippet, 120))
		if r.Title == "" || r.URL == "" {
			t.Fatalf("result %d has empty title or url", i+1)
		}
		if !strings.HasPrefix(r.URL, "http") {
			t.Fatalf("result %d url not absolute: %s", i+1, r.URL)
		}
	}
}

func minStr(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

var _ = time.Second
