package httptool

// Get 4xx / LoadCookies 边界补测。

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestGet4xxError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	c, _ := New(Config{})
	_, err := c.Get(srv.URL)
	if err == nil {
		t.Fatal("404 应报错")
	}
	he, ok := err.(*HTTPError)
	if !ok || he.Code != 404 {
		t.Errorf("应 HTTPError{404}, got %T %v", err, err)
	}
}

func TestLoadCookiesDir(t *testing.T) {
	dir := t.TempDir()
	// 合法 json cookie 文件（域名.example.com.json）
	_ = os.WriteFile(filepath.Join(dir, "example.com.json"),
		[]byte(`[{"name":"a","value":"1"}]`), 0o644)
	// 非 .json → 跳过
	_ = os.WriteFile(filepath.Join(dir, "note.txt"), []byte("x"), 0o644)
	// 非法 json → 跳过
	_ = os.WriteFile(filepath.Join(dir, "bad.com.json"), []byte(`{bad`), 0o644)
	c, _ := New(Config{CookieDir: dir})
	c.LoadCookies() // 不 panic 即可
}

func TestLoadCookiesNoDir(t *testing.T) {
	c, _ := New(Config{})
	c.LoadCookies() // CookieDir 空 → 直接返回
}
