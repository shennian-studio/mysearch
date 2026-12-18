package httptool

// Get 成功 200 / gzip / 500 补测。

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGet200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()
	c, _ := New(Config{})
	got, err := c.Get(srv.URL)
	if err != nil || got != "hello" {
		t.Errorf("Get 200 = %q err=%v", got, err)
	}
}

func TestGetGzip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		_, _ = gz.Write([]byte("zipped"))
		_ = gz.Close()
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()
	c, _ := New(Config{})
	got, err := c.Get(srv.URL)
	if err != nil || got != "zipped" {
		t.Errorf("gzip 解压 = %q err=%v", got, err)
	}
}

func TestGet500(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	c, _ := New(Config{})
	_, err := c.Get(srv.URL)
	if err == nil {
		t.Fatal("500 应报错")
	}
	if he, ok := err.(*HTTPError); !ok || he.Code != 500 {
		t.Errorf("应 HTTPError{500}, got %T %v", err, err)
	}
}
