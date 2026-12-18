package searxngmoli

// Search 全路径测试：mock moli.FetchFn，验证实例池/挑战/重试/解析/失败。

import (
	"errors"
	"testing"

	"mysearch/internal/moli"
	"mysearch/internal/search"
)

const searxngResultsHTML = `
<article class="result"><h3><a href="https://example.com/a">结果A</a></h3><span class="engine">bing</span>摘要</article>
<article class="result"><h3><a href="https://example.com/b">结果B</a></h3></article>
`

func TestSearchSuccess(t *testing.T) {
	orig := moli.FetchFn
	defer func() { moli.FetchFn = orig }()
	var calls int
	moli.FetchFn = func(bin, rawURL string, o moli.Opts, pool *moli.CookiePool, key string) (string, *moli.ChallengeInfo, error) {
		calls++
		if key != "example.com:ech" {
			t.Errorf("key = %q, want example.com:ech（手填 instances 默认 Mode=ech）", key)
		}
		return searxngResultsHTML, &moli.ChallengeInfo{Kind: "none"}, nil
	}
	p := NewWithEgress(`{"mihomo":"http://192.168.31.213:10007"}`)
	ctx := search.Ctx{Extra: map[string]string{
		"instances": "https://example.com",
	}}
	out, err := p.Search("go", 5, ctx)
	if err != nil {
		t.Fatalf("Search 失败: %v", err)
	}
	if len(out.Results) != 2 {
		t.Fatalf("应 2 条, got %d", len(out.Results))
	}
	if out.Provider != "searxng-moli@https://example.com" {
		t.Errorf("Provider = %q", out.Provider)
	}
	if calls == 0 {
		t.Error("FetchFn 未调用")
	}
}

func TestSearchAllFail(t *testing.T) {
	orig := moli.FetchFn
	defer func() { moli.FetchFn = orig }()
	moli.FetchFn = func(bin, rawURL string, o moli.Opts, pool *moli.CookiePool, key string) (string, *moli.ChallengeInfo, error) {
		return "", nil, errors.New("network down")
	}
	p := New()
	ctx := search.Ctx{Extra: map[string]string{"instances": "https://example.com"}}
	if _, err := p.Search("go", 5, ctx); err == nil {
		t.Error("全失败应返回错误")
	}
}

func TestSearchNoInstances(t *testing.T) {
	orig := moli.FetchFn
	defer func() { moli.FetchFn = orig }()
	moli.FetchFn = func(bin, rawURL string, o moli.Opts, pool *moli.CookiePool, key string) (string, *moli.ChallengeInfo, error) {
		return searxngResultsHTML, &moli.ChallengeInfo{Kind: "none"}, nil
	}
	p := New()
	// 无 instances → 默认 priv.au
	out, err := p.Search("go", 5, search.Ctx{Extra: map[string]string{}})
	if err != nil {
		t.Fatalf("Search 失败: %v", err)
	}
	if len(out.Results) != 2 {
		t.Errorf("默认实例应出 2 条, got %d", len(out.Results))
	}
}

func TestSearchEmptyResultsRetry(t *testing.T) {
	orig := moli.FetchFn
	defer func() { moli.FetchFn = orig }()
	var calls int
	moli.FetchFn = func(bin, rawURL string, o moli.Opts, pool *moli.CookiePool, key string) (string, *moli.ChallengeInfo, error) {
		calls++
		if calls == 1 {
			return "<html><body>PoW loading</body></html>", &moli.ChallengeInfo{Kind: "none"}, nil
		}
		return searxngResultsHTML, &moli.ChallengeInfo{Kind: "none"}, nil
	}
	p := New()
	ctx := search.Ctx{Extra: map[string]string{"instances": "https://example.com"}}
	out, err := p.Search("go", 5, ctx)
	if err != nil {
		t.Fatalf("Search 失败: %v", err)
	}
	if len(out.Results) != 2 {
		t.Errorf("重试后应 2 条, got %d", len(out.Results))
	}
	if calls != 2 {
		t.Errorf("应重试一次(2 次调用), got %d", calls)
	}
}
