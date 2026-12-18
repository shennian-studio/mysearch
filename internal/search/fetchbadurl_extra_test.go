package search

// FetchJSON / FetchForm 坏 URL（NewRequest err）补测。

import (
	"context"
	"net/http"
	"testing"
)

func TestFetchJSONBadURL(t *testing.T) {
	hc := &http.Client{}
	_, _, err := FetchJSON(hc, Ctx{Ctx: context.Background()}, "://bad", "GET", "", "", nil, nil)
	if err == nil {
		t.Error("坏 URL 应报错")
	}
	_, err2 := FetchForm(hc, Ctx{Ctx: context.Background()}, "://bad", nil)
	if err2 == nil {
		t.Error("坏 URL FetchForm 应报错")
	}
}
