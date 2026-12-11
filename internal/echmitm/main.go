// echmitm — ECH 出口节点（TLS 终结 + 本地 CA + ECH 重发）
//
// 用法：作为 HTTP 代理（CONNECT）供浏览器使用：
//
//	浏览器 → CONNECT host:443 → 本节点终结 TLS（本地 CA 证书）→ 解出 HTTP 请求
//	→ DoH 取真实 IP + HTTPS(SVCB) 记录取 ECHConfig → 用 ECH 跟目标站握手 → 转发请求/响应
//
// 浏览器侧需信任本地 CA（moli: --ca-cert <ca.pem>）。
package echmitm

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Config 出口节点配置
type Config struct {
	ListenAddr string // 监听地址，如 127.0.0.1:10090
	DoHURL     string // DoH 端点（RFC 8484）
	CAPath     string // 本地 CA 证书输出路径（供浏览器 --ca-cert 信任）
}

// DefaultConfig 返回默认配置
func DefaultConfig() Config {
	return Config{
		ListenAddr: "127.0.0.1:10090",
		DoHURL:     "https://edge.1molchuan.top/linuxdo",
		CAPath:     "/tmp/echmitm/ca.pem",
	}
}

// ---------------- 本地 CA ----------------

type localCA struct {
	cert   *x509.Certificate
	key    *ecdsa.PrivateKey
	der    []byte
	mu     sync.Mutex
	dohURL string
}

func newLocalCA(path, dohURL string) (*localCA, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "echmitm local CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0644); err != nil {
		return nil, err
	}
	return &localCA{cert: cert, key: key, der: der, dohURL: dohURL}, nil
}

func (ca *localCA) leaf(host string) (*tls.Certificate, error) {
	ca.mu.Lock()
	defer ca.mu.Unlock()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	sn, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: sn,
		Subject:      pkix.Name{CommonName: host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{host},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return nil, err
	}
	return &tls.Certificate{Certificate: [][]byte{der, ca.der}, PrivateKey: key}, nil
}

// ---------------- DoH ----------------

func dohQuery(dohURL, name string, qtype uint16) ([]byte, error) {
	var qname []byte
	for _, part := range strings.Split(name, ".") {
		qname = append(qname, byte(len(part)))
		qname = append(qname, []byte(part)...)
	}
	qname = append(qname, 0)
	msg := []byte{0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	msg = append(msg, qname...)
	msg = append(msg, byte(qtype>>8), byte(qtype), 0x00, 0x01)
	b64 := base64.RawURLEncoding.EncodeToString(msg)
	req, _ := http.NewRequest("GET", dohURL+"?dns="+b64, nil)
	req.Header.Set("Accept", "application/dns-message")
	c := &http.Client{Timeout: 10 * time.Second}
	r, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	return io.ReadAll(r.Body)
}

func readDNSName(b []byte, off int) (string, int, error) {
	var parts []string
	visited := map[int]bool{}
	for {
		if off >= len(b) {
			return "", 0, fmt.Errorf("dns name overrun")
		}
		l := int(b[off])
		if l&0xc0 == 0xc0 {
			if off+1 >= len(b) {
				return "", 0, fmt.Errorf("dns pointer overrun")
			}
			ptr := (int(l&0x3f) << 8) | int(b[off+1])
			if visited[ptr] {
				return "", 0, fmt.Errorf("dns pointer loop")
			}
			visited[ptr] = true
			part, _, err := readDNSName(b, ptr)
			if err != nil {
				return "", 0, err
			}
			parts = append(parts, part)
			off += 2
			break
		}
		if l == 0 {
			off++
			break
		}
		off++
		if off+l > len(b) {
			return "", 0, fmt.Errorf("dns label overrun")
		}
		parts = append(parts, string(b[off:off+l]))
		off += l
	}
	return strings.Join(parts, "."), off, nil
}

// parseDNS 返回 A 记录 IP 与 HTTPS(SVCB) 记录中的 ECHConfigList(key=5)
func parseDNS(resp []byte) (ips []string, ech []byte) {
	if len(resp) < 14 {
		return nil, nil
	}
	ancount := int(binary.BigEndian.Uint16(resp[6:8]))
	off := 12
	for off < len(resp) && resp[off] != 0 {
		off++
	}
	if off < len(resp) {
		off++
	}
	if off+4 > len(resp) {
		return nil, nil
	}
	off += 4 // qtype + qclass
	for i := 0; i < ancount; i++ {
		if off >= len(resp) {
			break
		}
		_, o2, err := readDNSName(resp, off)
		if err != nil {
			break
		}
		off = o2
		if off+10 > len(resp) {
			break
		}
		rtype := binary.BigEndian.Uint16(resp[off : off+2])
		rdlen := int(binary.BigEndian.Uint16(resp[off+8 : off+10]))
		off += 10
		if off+rdlen > len(resp) {
			break
		}
		rdata := resp[off : off+rdlen]
		off += rdlen
		if rtype == 1 && rdlen == 4 {
			ips = append(ips, net.IP(rdata).String())
		}
		if rtype == 65 && rdlen > 6 { // HTTPS / SVCB
			p := 2 // priority
			_, p2, err := readDNSName(rdata, p)
			if err != nil {
				continue
			}
			p = p2
			for p+4 <= len(rdata) {
				key := binary.BigEndian.Uint16(rdata[p : p+2])
				vlen := int(binary.BigEndian.Uint16(rdata[p+2 : p+4]))
				if p+4+vlen > len(rdata) {
					break
				}
				val := rdata[p+4 : p+4+vlen]
				p += 4 + vlen
				if key == 5 { // ech
					ech = append([]byte(nil), val...)
				}
			}
		}
	}
	return ips, ech
}

// ---------------- ECH 上游连接 ----------------

// dialECH 用 DoH 解析真实 IP + ECH 握手，连到目标站
func dialECH(dohURL, domain string) (net.Conn, bool, error) {
	aResp, err := dohQuery(dohURL, domain, 1)
	if err != nil {
		return nil, false, fmt.Errorf("doh A: %w", err)
	}
	ips, _ := parseDNS(aResp)
	if len(ips) == 0 {
		return nil, false, fmt.Errorf("no A record for %s", domain)
	}
	ip := ips[0]

	var ech []byte
	if httpsResp, err := dohQuery(dohURL, domain, 65); err == nil {
		_, ech = parseDNS(httpsResp)
	}

	cfg := &tls.Config{
		ServerName:                     domain,
		InsecureSkipVerify:             true,
		NextProtos:                     []string{"http/1.1"},
		EncryptedClientHelloConfigList: ech,
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", net.JoinHostPort(ip, "443"), cfg)
	if err != nil {
		return nil, false, fmt.Errorf("tls dial %s(%s): %w", domain, ip, err)
	}
	accepted := conn.ConnectionState().ECHAccepted
	return conn, accepted, nil
}

// forwardUpstream 把客户端请求用 ECH 转发到目标站，返回原始响应字节
func forwardUpstream(dohURL, method, host, path string, hdr http.Header, body []byte) ([]byte, error) {
	conn, accepted, err := dialECH(dohURL, host)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	var req strings.Builder
	fmt.Fprintf(&req, "%s %s HTTP/1.1\r\n", method, path)
	fmt.Fprintf(&req, "Host: %s\r\n", host)
	for k, vv := range hdr {
		switch strings.ToLower(k) {
		case "proxy-connection", "connection", "proxy-authorization", "host":
			continue
		}
		for _, v := range vv {
			fmt.Fprintf(&req, "%s: %s\r\n", k, v)
		}
	}
	fmt.Fprintf(&req, "Connection: close\r\n\r\n")
	if _, err := conn.Write([]byte(req.String())); err != nil {
		return nil, fmt.Errorf("write upstream req: %w", err)
	}
	if len(body) > 0 {
		if _, err := conn.Write(body); err != nil {
			return nil, fmt.Errorf("write upstream body: %w", err)
		}
	}
	raw, err := io.ReadAll(conn)
	if err != nil {
		return nil, fmt.Errorf("read upstream: %w (got %d bytes so far)", err, len(raw))
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty upstream response for %s", path)
	}
	log.Printf("[upstream] %s %s%s echAccepted=%v resp=%d bytes", method, host, path, accepted, len(raw))
	if method == "POST" {
		head := raw
		if len(head) > 600 {
			head = head[:600]
		}
		log.Printf("[upstream POST body] %s", strings.ReplaceAll(string(head), "\r\n", " | "))
	}
	return raw, nil
}

// ---------------- MITM 处理 ----------------

func (ca *localCA) serve(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)

	req, err := http.ReadRequest(br)
	if err != nil {
		log.Printf("[mitm] read request: %v", err)
		return
	}
	if req.Method != "CONNECT" {
		log.Printf("[mitm] unsupported method %s", req.Method)
		return
	}
	host := req.URL.Hostname()
	if host == "" {
		host = req.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
	}
	log.Printf("[mitm] CONNECT %s", host)

	if _, err := conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		return
	}

	leaf, err := ca.leaf(host)
	if err != nil {
		log.Printf("[mitm] mint cert: %v", err)
		return
	}
	tconn := tls.Server(conn, &tls.Config{
		Certificates: []tls.Certificate{*leaf},
		NextProtos:   []string{"http/1.1"},
	})
	if err := tconn.Handshake(); err != nil {
		log.Printf("[mitm] tls handshake with client: %v", err)
		return
	}
	defer tconn.Close()

	tbr := bufio.NewReader(tconn)
	for {
		creq, err := http.ReadRequest(tbr)
		if err != nil {
			return
		}
		path := creq.URL.RequestURI()
		if path == "" {
			path = "/"
		}
		var body []byte
		if creq.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(creq.Body, 32<<20))
		}
		raw, err := forwardUpstream(ca.dohURL, creq.Method, host, path, creq.Header, body)
		if err != nil {
			log.Printf("[mitm] upstream failed: %v", err)
			fmt.Fprintf(tconn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			return
		}
		if _, err := tconn.Write(raw); err != nil {
			return
		}
		// 上游已 Connection: close，逐个响应后结束
		return
	}
}

// Run 启动 ECH 出口节点，阻塞运行
func Run(cfg Config) error {
	ca, err := newLocalCA(cfg.CAPath, cfg.DoHURL)
	if err != nil {
		return fmt.Errorf("ca: %w", err)
	}
	log.Printf("local CA written to %s", cfg.CAPath)

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	log.Printf("echmitm listening on %s (DoH: %s)", cfg.ListenAddr, cfg.DoHURL)
	for {
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		go ca.serve(c)
	}
}
