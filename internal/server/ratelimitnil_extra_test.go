package server

// rateLimitMiddleware webfetchLimiter nil 分支补测。

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"mysearch/internal/config"
)

func TestRateLimitWebfetchLimiterNil(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	rc := config.RateLimitConfig{Enabled: true, RequestsPerMinute: 100, Burst: 100}
	s.InitRateLimit()
	_ = rc
	s.webfetchLimiter = nil
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	rec := httptest.NewRecorder()
	s.rateLimitMiddleware(next).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/webfetch", nil))
	if rec.Code != 200 {
		t.Errorf("webfetchLimiter nil 应放行, got %d", rec.Code)
	}
}
