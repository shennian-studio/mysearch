package webfetch

// Extract 注入 fake fetchJSONFn 补测（避免真实 moli exec）。

import (
	"errors"
	"testing"

	"mysearch/internal/moli"
)

func TestExtractInject(t *testing.T) {
	old := fetchJSONFn
	t.Cleanup(func() { fetchJSONFn = old })

	// 成功路径
	fetchJSONFn = func(bin, rawURL string, o moli.Opts) (moli.FetchMeta, error) {
		return moli.FetchMeta{Title: "T", HTML: "<h1>正文</h1>", FinalURL: "https://example.com/a", Status: 200}, nil
	}
	r, err := Extract("moli", "https://example.com/a", moli.Opts{})
	if err != nil {
		t.Fatalf("应成功: %v", err)
	}
	if r.Title != "T" || r.StatusCode != 200 {
		t.Errorf("结果异常: %+v", r)
	}

	// err 路径
	fetchJSONFn = func(bin, rawURL string, o moli.Opts) (moli.FetchMeta, error) {
		return moli.FetchMeta{}, errors.New("boom")
	}
	if _, err := Extract("moli", "https://example.com/a", moli.Opts{}); err == nil {
		t.Error("应报错")
	}
	// url 空（不触 fetchJSONFn）
	fetchJSONFn = func(bin, rawURL string, o moli.Opts) (moli.FetchMeta, error) {
		t.Fatal("空 url 不应调 fetchJSONFn")
		return moli.FetchMeta{}, nil
	}
	if _, err := Extract("moli", "  ", moli.Opts{}); err == nil {
		t.Error("空 url 应报错")
	}
}
