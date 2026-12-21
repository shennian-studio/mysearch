package search

import (
	"context"
	"net"
	"testing"
)

// TestForcedNetwork 核心回归：此前只返回裸 net.Dialer、network 仍是 "tcp"，
// 导致配了 ipv4 也走 IPv6，ipFamily 形同虚设。
func TestForcedNetwork(t *testing.T) {
	cases := []struct{ fam, src, want string }{
		{"", "", "tcp4"},        // 默认沿用强制 IPv4
		{"ipv4", "", "tcp4"},    // 显式 IPv4
		{"ipv6", "", "tcp6"},    // 显式 IPv6（此前错成 "tcp"）
		{"any", "", "tcp"},      // 不限制
		{"  IPv6 ", "", "tcp6"}, // 大小写/空格容错
		{"IPV4", "", "tcp4"},
		// 未指定家族但绑了 IPv6 源地址 → 必须 tcp6
		{"", "2408:8256:88a:2fc8::aa01", "tcp6"},
		// 未指定家族但绑了 IPv4 源地址 → tcp4
		{"", "192.168.31.213", "tcp4"},
		// 显式 ipv6 + IPv4 源地址：家族优先（由 validate 拦这种矛盾配置）
		{"ipv6", "192.168.31.213", "tcp6"},
	}
	for _, c := range cases {
		if got := forcedNetwork(c.fam, c.src); got != c.want {
			t.Errorf("forcedNetwork(%q,%q) = %q, want %q", c.fam, c.src, got, c.want)
		}
	}
}

// TestDialFuncForSourceIPBinding 源地址真的被写进 LocalAddr。
func TestDialFuncForSourceIPBinding(t *testing.T) {
	for _, src := range []string{"2408:8256:88a:2fc8::aa01", "192.168.31.213"} {
		d := baseDialer(src)
		ta, ok := d.LocalAddr.(*net.TCPAddr)
		if !ok {
			t.Fatalf("sourceIP %q: LocalAddr 未设置", src)
		}
		if ta.IP.String() != src {
			t.Errorf("LocalAddr.IP = %v, want %s", ta.IP, src)
		}
	}
	// 空 sourceIP 不应设置 LocalAddr（否则会绑错地址）
	if d := baseDialer(""); d.LocalAddr != nil {
		t.Errorf("空 sourceIP 不该设 LocalAddr, got %v", d.LocalAddr)
	}
	// 非法字符串忽略而非 panic
	if d := baseDialer("not-an-ip"); d.LocalAddr != nil {
		t.Errorf("非法 sourceIP 应忽略, got %v", d.LocalAddr)
	}
}

// TestDialIPv4ToLocalIPv4 强制 IPv4 时连本地 IPv4 回环成功。
func TestDialIPv4ToLocalIPv4(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no ipv4 loopback")
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			c.Close()
		}
	}()
	conn, err := dialFuncFor(Egress{IPFamily: "ipv4"})(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("ipv4 dial failed: %v", err)
	}
	defer conn.Close()
	if conn.RemoteAddr().(*net.TCPAddr).IP.To4() == nil {
		t.Error("应为 IPv4 连接")
	}
}

// TestDialIPv6ToLocalIPv6 强制 IPv6 时连本地 IPv6 回环成功。
func TestDialIPv6ToLocalIPv6(t *testing.T) {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("no ipv6 loopback available")
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			c.Close()
		}
	}()
	conn, err := dialFuncFor(Egress{IPFamily: "ipv6"})(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Skipf("ipv6 dial unavailable: %v", err)
	}
	defer conn.Close()
	if conn.RemoteAddr().(*net.TCPAddr).IP.To4() != nil {
		t.Error("应为 IPv6 连接")
	}
}

// TestDialIPv6RejectsIPv4Addr 强制 IPv6 时连 IPv4 地址必须失败——
// 这是「真的强制」的关键证据（此前 ipFamily 无效时这里会连上）。
func TestDialIPv6RejectsIPv4Addr(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no ipv4 loopback")
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			c.Close()
		}
	}()
	if _, err := dialFuncFor(Egress{IPFamily: "ipv6"})(context.Background(), "tcp", ln.Addr().String()); err == nil {
		t.Error("ipv6 拨 IPv4 地址应失败，说明地址族未被强制")
	}
}
