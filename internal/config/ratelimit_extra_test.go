package config

// RateLimitConfig 显式值分支补测。

import "testing"

func TestRatePerSecondExplicit(t *testing.T) {
	rc := &RateLimitConfig{RequestsPerMinute: 120}
	if got := rc.RatePerSecond(); got != 2.0 {
		t.Errorf("RatePerSecond = %v, want 2", got)
	}
	rc2 := &RateLimitConfig{WebfetchPerMinute: 30}
	if got := rc2.WebfetchRatePerSecond(); got != 0.5 {
		t.Errorf("WebfetchRatePerSecond = %v, want 0.5", got)
	}
	// ConcurrencyTimeout
	rc3 := &RateLimitConfig{ConcurrencyTimeoutMs: 5000}
	if got := rc3.ConcurrencyTimeout(); got.Milliseconds() != 5000 {
		t.Errorf("ConcurrencyTimeout = %v", got)
	}
}
