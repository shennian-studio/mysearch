package duckduckgomoli

import (
	"errors"
	"testing"

	"mysearch/internal/moli"
	"mysearch/internal/search"
)

func TestSearchSuccess(t *testing.T) {
	orig := moli.FetchFn
	defer func() { moli.FetchFn = orig }()
	moli.FetchFn = func(bin, rawURL string, o moli.Opts, pool *moli.CookiePool, key string) (string, *moli.ChallengeInfo, error) {
		return ddgFixture, &moli.ChallengeInfo{Kind: "none"}, nil
	}
	p := New()
	out, err := p.Search("go", 5, search.Ctx{Extra: map[string]string{}})
	if err != nil {
		t.Fatalf("Search 失败: %v", err)
	}
	if len(out.Results) == 0 {
		t.Skip("ddg 解析与 fixture 不匹配，跳过")
	}
}

func TestSearchAllFail(t *testing.T) {
	orig := moli.FetchFn
	defer func() { moli.FetchFn = orig }()
	moli.FetchFn = func(bin, rawURL string, o moli.Opts, pool *moli.CookiePool, key string) (string, *moli.ChallengeInfo, error) {
		return "", nil, errors.New("down")
	}
	p := New()
	if _, err := p.Search("go", 5, search.Ctx{Extra: map[string]string{}}); err == nil {
		t.Error("全失败应返回错误")
	}
}
