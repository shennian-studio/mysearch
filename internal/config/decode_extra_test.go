package config

// Instance / ProxyPool UnmarshalJSON 补测（isActive/Enabled 缺失默认）。

import (
	"encoding/json"
	"testing"
)

func TestInstanceUnmarshalDefault(t *testing.T) {
	// Enabled 缺失 → true
	var i Instance
	if err := json.Unmarshal([]byte(`{"id":"x","template":"bing"}`), &i); err != nil {
		t.Fatal(err)
	}
	if !i.Enabled {
		t.Error("Enabled 缺失应 true")
	}
	// 显式 false
	var i2 Instance
	if err := json.Unmarshal([]byte(`{"id":"y","template":"bing","enabled":false}`), &i2); err != nil {
		t.Fatal(err)
	}
	if i2.Enabled {
		t.Error("enabled:false 应 false")
	}
	// 非法 JSON
	var i3 Instance
	if err := json.Unmarshal([]byte(`bad`), &i3); err == nil {
		t.Error("非法 JSON 应报错")
	}
}

func TestProxyPoolUnmarshalDefault(t *testing.T) {
	// IsActive 缺失 → true
	var p ProxyPool
	if err := json.Unmarshal([]byte(`{"name":"a"}`), &p); err != nil {
		t.Fatal(err)
	}
	if !p.IsActive {
		t.Error("IsActive 缺失应 true")
	}
	// 显式 false
	var p2 ProxyPool
	if err := json.Unmarshal([]byte(`{"name":"b","isActive":false}`), &p2); err != nil {
		t.Fatal(err)
	}
	if p2.IsActive {
		t.Error("isActive:false 应 false")
	}
	// 非法 JSON
	var p3 ProxyPool
	if err := json.Unmarshal([]byte(`bad`), &p3); err == nil {
		t.Error("非法 JSON 应报错")
	}
}
