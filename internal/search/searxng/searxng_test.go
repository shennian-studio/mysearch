package searxng

import "testing"

func TestParseEgress(t *testing.T) {
	m := parseEgress(`{"mihomo":"http://127.0.0.1:10020","ech":"https://ech.example.com"}`)
	if m["mihomo"] != "http://127.0.0.1:10020" || m["ech"] != "https://ech.example.com" {
		t.Errorf("parseEgress 错: %v", m)
	}
	// 非法 JSON → 空 map（不 panic）
	if m := parseEgress("not json"); len(m) != 0 {
		t.Errorf("非法 JSON 应空: %v", m)
	}
	if m := parseEgress(""); len(m) != 0 {
		t.Errorf("空应空: %v", m)
	}
}

func TestInstanceInfoIsBlocked(t *testing.T) {
	if !(InstanceInfo{Mode: "blocked"}).IsBlocked() {
		t.Errorf("blocked 应 true")
	}
	if (InstanceInfo{Mode: "ech"}).IsBlocked() {
		t.Errorf("ech 不应 blocked")
	}
}
