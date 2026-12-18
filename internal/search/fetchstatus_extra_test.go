package search

// FetchJSON 非 200 + POST + FetchForm 非 200 补测。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchJSONErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	hc := &http.Client{}
	_, status, err := FetchJSON(hc, Ctx{Ctx: context.Background()}, srv.URL, "GET", "", "", nil, nil)
	if err != nil {
		t.Fatalf("FetchJSON 不应报错（返回 status）: %v", err)
	}
	if status != 503 {
		t.Errorf("status = %d", status)
	}
}

func TestFetchJSONPost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("应 POST, got %s", r.Method)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	hc := &http.Client{}
	body, status, err := FetchJSON(hc, Ctx{Ctx: context.Background()}, srv.URL, "POST", "", "", nil, map[string]string{"a": "1"})
	if err != nil || status != 200 {
		t.Errorf("POST FetchJSON 失败: %v %d", err, status)
	}
	if string(body) != `{"ok":true}` {
		t.Errorf("body = %q", body)
	}
}

func TestFetchFormErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	hc := &http.Client{}
	_, err := FetchForm(hc, Ctx{Ctx: context.Background()}, srv.URL, map[string][]string{"q": {"golang"}})
	if err == nil {
		t.Error("非 200 应报错")
	}
}
