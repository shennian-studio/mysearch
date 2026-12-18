package server

// clientKey 边界补测（SplitHostPort err / XFF 空 / X-Real-IP）。

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientKeyNoPort(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "no-port-here"
	if got := s.clientKey(r); got != "no-port-here" {
		t.Errorf("无冒号应返回原值, got %q", got)
	}
}

func TestClientKeyTrustedHeaders(t *testing.T) {
	s := newHandlerServer(t, &fakeLibService{})
	s.cfg.RateLimit.TrustProxyHeaders = true
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:9999"
	// XFF 空 → X-Real-IP
	r.Header.Set("X-Real-IP", "1.2.3.4")
	if got := s.clientKey(r); got != "xff:1.2.3.4" {
		t.Errorf("X-Real-IP = %q", got)
	}
	// XFF 有值 → 取第一跳
	r.Header.Set("X-Forwarded-For", "5.6.7.8, 9.9.9.9")
	if got := s.clientKey(r); got != "xff:5.6.7.8" {
		t.Errorf("XFF 第一跳 = %q", got)
	}
	// XFF 全空白 → 回 RemoteAddr
	r.Header.Set("X-Forwarded-For", "  ")
	if got := s.clientKey(r); got != "xff:1.2.3.4" {
		t.Errorf("XFF 空白应回 X-Real-IP, got %q", got)
	}
}
