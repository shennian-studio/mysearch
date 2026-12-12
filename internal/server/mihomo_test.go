package server

// mihomo 配置解析测试：listeners 块解析、YAML 去引号、端口校验、池名净化。

import "testing"

const mihomoYAML = `mixed-port: 7890
external-controller: 0.0.0.0:9090
listeners:
  - name: "EXIT_10000"
    type: http
    port: 10000
    proxy: "🇭🇰【亚洲】香港01丨直连"
    listen: 0.0.0.0
  - name: 'EXIT_10020'
    type: http
    port: 10020
    proxy: '🇯🇵 免费-日本1-Ver.7'
rules:
  - MATCH,DIRECT
`

func TestParseListeners(t *testing.T) {
	ls := ParseListeners(mihomoYAML)
	if len(ls) != 2 {
		t.Fatalf("want 2 listeners, got %d: %+v", len(ls), ls)
	}
	if ls[0].Name != "EXIT_10000" {
		t.Errorf("name should be unquoted: %q", ls[0].Name)
	}
	if ls[0].Port != 10000 || ls[0].Type != "http" {
		t.Errorf("unexpected listener: %+v", ls[0])
	}
	if ls[0].Node != "🇭🇰【亚洲】香港01丨直连" {
		t.Errorf("proxy name: %q", ls[0].Node)
	}
	if ls[1].Name != "EXIT_10020" || ls[1].Port != 10020 {
		t.Errorf("unexpected second listener: %+v", ls[1])
	}
}

func TestParseListenersStopsAtNextTopLevelKey(t *testing.T) {
	ls := ParseListeners(mihomoYAML)
	for _, l := range ls {
		if l.Port == 7890 {
			t.Error("mixed-port should not be parsed as listener")
		}
	}
}

func TestParseListenersEmpty(t *testing.T) {
	if got := ParseListeners("mixed-port: 7890\n"); len(got) != 0 {
		t.Errorf("no listeners block => 0, got %d", len(got))
	}
}

func TestParseListenersSkipsInvalidPort(t *testing.T) {
	yaml := `listeners:
  - name: bad
    type: http
    port: not-a-number
`
	if got := ParseListeners(yaml); len(got) != 0 {
		t.Errorf("invalid port should be dropped, got %+v", got)
	}
}

func TestUnquoteYAML(t *testing.T) {
	cases := map[string]string{
		`"abc"`:    "abc",
		`'abc'`:    "abc",
		`abc`:      "abc",
		`  "a b" `: "a b",
	}
	for in, want := range cases {
		if got := unquoteYAML(in); got != want {
			t.Errorf("unquoteYAML(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSanitizePoolName(t *testing.T) {
	got := sanitizePoolName("EXIT_10000")
	if got == "" {
		t.Error("should produce non-empty name")
	}
	for _, r := range got {
		if !(r == '-' || r == '_' || r == '.' || (r >= '0' && r <= '9') ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			t.Errorf("pool name should be sanitized, got %q (bad char %q)", got, r)
			break
		}
	}
}
