package search

// NewHTTPClient/NewPlainHTTPClient/FetchHTML 分支补测（httptest）。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewHTTPClientProxy(t *testing.T) {
	// 合法代理 → 成功
	hc, err := NewHTTPClient(Ctx{Ctx: context.Background(), Egress: Egress{Proxy: "http://127.0.0.1:10090"}, TimeoutMs: 5000})
	if err != nil {
		t.Fatalf("合法代理应成功: %v", err)
	}
	if hc == nil {
		t.Fatal("客户端非 nil")
	}
	// 非法代理 → 报错
	if _, err := NewHTTPClient(Ctx{Ctx: context.Background(), Egress: Egress{Proxy: "::bad::"}, TimeoutMs: 5000}); err == nil {
		t.Error("非法代理应报错")
	}
}

func TestNewPlainHTTPClientExtra(t *testing.T) {
	hc, err := NewPlainHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	if err != nil || hc == nil {
		t.Fatalf("直连应成功: %v", err)
	}
	// 非法代理 → 报错
	if _, err := NewPlainHTTPClient(Ctx{Ctx: context.Background(), Egress: Egress{Proxy: "::bad::"}, TimeoutMs: 5000}); err == nil {
		t.Error("非法代理应报错")
	}
}

func TestFetchHTMLExtra(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>结果</html>"))
	}))
	defer srv.Close()
	hc, _ := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	got, err := FetchHTML(hc, Ctx{Ctx: context.Background()}, srv.URL, "")
	if err != nil || got != "<html>结果</html>" {
		t.Errorf("FetchHTML: %q %v", got, err)
	}
}

func TestFetchHTML4xxKeepsBody(t *testing.T) {
	// 4xx 保留正文（供 HTML 回退解析）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("<html>rate limited body</html>"))
	}))
	defer srv.Close()
	hc, _ := NewHTTPClient(Ctx{Ctx: context.Background(), TimeoutMs: 5000})
	got, err := FetchHTML(hc, Ctx{Ctx: context.Background()}, srv.URL, "https://ref.example")
	if err != nil {
		t.Fatalf("4xx 不应报错: %v", err)
	}
	if got != "<html>rate limited body</html>" {
		t.Errorf("应保留正文: %q", got)
	}
}
