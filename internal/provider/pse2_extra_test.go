package provider

// pse pagemap 图片 + HTTP 500 分支补测。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGooglePSEPagemap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[{"title":"G1","link":"https://g.com","snippet":"gs",
			"pagemap":{"cse_image":[{"src":"https://img.com/a.png"}]}}]}`))
	}))
	defer srv.Close()
	p := &pseProvider{}
	out, err := p.Search("q", 5, testCtx(srv.URL))
	if err != nil || len(out.Results) == 0 {
		t.Fatalf("搜索失败: %v", err)
	}
	if out.Results[0].ImageURL == nil || *out.Results[0].ImageURL != "https://img.com/a.png" {
		t.Errorf("pagemap 图片未解析: %+v", out.Results[0])
	}
}

func TestGooglePSEHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()
	p := &pseProvider{}
	if _, err := p.Search("q", 5, testCtx(srv.URL)); err == nil {
		t.Error("HTTP 500 应报错")
	}
}
