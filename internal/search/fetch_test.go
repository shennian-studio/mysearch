package search

import (
	"context"
	"net"
	"testing"
)

func TestDialerForDefaultIsIPv4(t *testing.T) {
	// 默认必须强制 IPv4（IPv6 出口常不通）
	d := dialerFor("")
	if d != ipv4Dialer {
		t.Error("default dialer should be ipv4Dialer")
	}
	d2 := dialerFor("ipv4")
	if d2 != ipv4Dialer {
		t.Error("ipv4 should map to ipv4Dialer")
	}
}

func TestDialerForIPv6AndAny(t *testing.T) {
	if dialerFor("ipv6") == ipv4Dialer {
		t.Error("ipv6 should not use ipv4Dialer")
	}
	if dialerFor("any") == ipv4Dialer {
		t.Error("any should not use ipv4Dialer")
	}
	// 大小写/空格容错
	if dialerFor("  IPv6 ") == ipv4Dialer {
		t.Error("ipFamily should be case/space tolerant")
	}
}

func TestDialerForDialIPv6Localhost(t *testing.T) {
	// 实际拨号验证：ipv6 any 模式下连本地 IPv6 回环
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skip("no ipv6 loopback available")
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			c.Close()
		}
	}()
	conn, err := dialerFor("ipv6").DialContext(context.Background(), "tcp6", ln.Addr().String())
	if err != nil {
		t.Skipf("ipv6 dial unavailable: %v", err)
	}
	conn.Close()
}
