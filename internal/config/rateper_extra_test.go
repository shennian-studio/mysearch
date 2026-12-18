package config

// RatePerSecond / WebfetchRatePerSecond 默认值分支补测。

import (
	"testing"
)

func TestRatePerSecondDefault(t *testing.T) {
	rc := RateLimitConfig{} // 零值
	if got := rc.RatePerSecond(); got != 2 {
		t.Errorf("默认 RatePerSecond 应 2, got %v", got)
	}
	if got := rc.WebfetchRatePerSecond(); got != 10.0/60 {
		t.Errorf("默认 WebfetchRatePerSecond 应 10/60, got %v", got)
	}
	// 显式值
	rc2 := RateLimitConfig{RequestsPerMinute: 60, WebfetchPerMinute: 30}
	if got := rc2.RatePerSecond(); got != 1.0 {
		t.Errorf("60/min 应 1/s, got %v", got)
	}
	if got := rc2.WebfetchRatePerSecond(); got != 0.5 {
		t.Errorf("30/min 应 0.5/s, got %v", got)
	}
}
