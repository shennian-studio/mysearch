// echmitm — ECH 出口节点（TLS 终结 + 本地 CA + ECH 重发）
//
// 两种代理模式：
//  1. CONNECT 隧道：浏览器（moli）→ CONNECT host:443 → 本节点终结 TLS（本地 CA 签发
//     目标域名证书）→ 解出 HTTP 请求 → DoH 取真实 IP + ECH 握手 → 转发。浏览器侧用
//     --ca-cert 信任本地 CA（moli: --ca-cert <ca.pem>）。
//  2. 绝对 URI 正向代理：普通 HTTP 客户端 → GET https://host/path → 本节点用目标 URL
//     直接抓取（DoH+ECH）→ 返回响应。供 Node/Bun fetch（undici Agent.proxy）等
//     不做 CONNECT 隧道、而是发绝对 URI 的客户端使用，无需信任本地 CA。
//
// 管理端点（非 CONNECT 请求）：
//
//	GET /healthz  → {"ok":true,"fingerprint":"...","uptime_sec":...}
//	GET /ca.pem   → 本地 CA 证书（下载后供浏览器 --ca-cert 使用）
//
// CA 持久化：若 cfg.CAPath 与 cfg.CAKeyPath 同目录已有一对 CA，则复用（重启不换 CA，
// 客户端无需重新信任）。
package echmitm

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	utls "github.com/refraction-networking/utls"
	"golang.org/x/net/http2"
)

// Config 出口节点配置
type Config struct {
	ListenAddr string // 监听地址，如 127.0.0.1:10090
	DoHURL     string // DoH 端点（RFC 8484）
	CAPath     string // 本地 CA 证书路径（供浏览器 --ca-cert 信任）
	CAKeyPath  string // 本地 CA 私钥路径（与 CAPath 同目录持久化；留空则自动推导）
	// Fingerprint 决定上游 TLS 指纹：
	//   "stdlib" —— Go 标准库 crypto/tls（默认，零依赖）
	//   "chrome" —— uTLS + Chrome ClientHello parrot（JA3/JA4 伪装成浏览器）
	//   "firefox" —— uTLS + Firefox ClientHello parrot
	Fingerprint string
}

// DefaultConfig 返回默认配置
func DefaultConfig() Config {
	return Config{
		ListenAddr:  "127.0.0.1:10090",
		DoHURL:      "https://edge.1molchuan.top/linuxdo",
		CAPath:      "/tmp/echmitm/ca.pem",
		CAKeyPath:   "",
		Fingerprint: "stdlib",
	}
}

// caKeyPath 推导 CA 私钥路径：与证书同目录的 ca-key.pem
func caKeyPath(cfg Config) string {
	if cfg.CAKeyPath != "" {
		return cfg.CAKeyPath
	}
	dir := filepath.Dir(cfg.CAPath)
	return filepath.Join(dir, "ca-key.pem")
}

// ---------------- 本地 CA ----------------

type localCA struct {
	cert        *x509.Certificate
	key         *ecdsa.PrivateKey
	der         []byte
	mu          sync.Mutex
	dohURL      string
	fingerprint string
	startedAt   time.Time
}

// loadOrCreateCA 优先复用磁盘上的 CA（证书+私钥同时存在），否则生成新 CA 并写盘。
func loadOrCreateCA(certPath, keyPath, dohURL, fingerprint string) (*localCA, error) {
	if c, err := loadCA(certPath, keyPath, dohURL, fingerprint); err == nil {
		log.Printf("local CA loaded from %s (key %s)", certPath, keyPath)
		return c, nil
	}
	return createCA(certPath, keyPath, dohURL, fingerprint)
}

func loadCA(certPath, keyPath, dohURL, fingerprint string) (*localCA, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	certBlock, _ := pem.Decode(certPEM)
	if certBlock == nil {
		return nil, fmt.Errorf("invalid CA cert PEM")
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, fmt.Errorf("invalid CA key PEM")
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, err
	}
	key, err := x509.ParseECPrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, err
	}
	return &localCA{cert: cert, key: key, der: certBlock.Bytes, dohURL: dohURL, fingerprint: fingerprint, startedAt: time.Now()}, nil
}

func createCA(path, keyPath, dohURL, fingerprint string) (*localCA, error) {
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
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0644); err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		return nil, err
	}
	log.Printf("local CA created: cert=%s key=%s", path, keyPath)
	return &localCA{cert: cert, key: key, der: der, dohURL: dohURL, fingerprint: fingerprint, startedAt: time.Now()}, nil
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

type dialTarget struct {
	host   string // SNI / 目标域名
	ip     string // DoH 解析出的真实 IP
	port   string // 目标端口（如 443）
	scheme string // "https"（默认，ECH-TLS）|"http"（明文 TCP）
}

// dialPlain 明文 TCP 到目标（http 目标用）：DoH 解析后直连，不走 TLS/ECH
func dialPlain(dohURL, domain, port string) (net.Conn, error) {
	aResp, err := dohQuery(dohURL, domain, 1)
	if err != nil {
		return nil, fmt.Errorf("doh A: %w", err)
	}
	ips, _ := parseDNS(aResp)
	if len(ips) == 0 {
		return nil, fmt.Errorf("no A record for %s", domain)
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	return dialer.Dial("tcp", net.JoinHostPort(ips[0], port))
}

// utlsID 按指纹名选 uTLS 的浏览器 ClientHello ID
func utlsID(fingerprint string) (utls.ClientHelloID, bool) {
	switch strings.ToLower(fingerprint) {
	case "chrome":
		return utls.HelloChrome_133, true
	case "firefox":
		return utls.HelloFirefox_99, true
	default:
		var zero utls.ClientHelloID
		return zero, false
	}
}

// utlsForceALPN 把 spec 里的 ALPN 扩展替换为指定列表
func utlsForceALPN(exts []utls.TLSExtension, alpn []string) []utls.TLSExtension {
	for i, e := range exts {
		if _, ok := e.(*utls.ALPNExtension); ok {
			exts[i] = &utls.ALPNExtension{AlpnProtocols: alpn}
		}
	}
	return exts
}

// dialECH 用 DoH 解析真实 IP + ECH 握手，连到目标站。
// fingerprint 为 "chrome"/"firefox" 时用 uTLS 伪装浏览器 TLS 指纹。
func dialECH(dohURL string, t dialTarget, fingerprint string) (net.Conn, bool, error) {
	domain := t.host
	port := t.port
	if port == "" {
		port = "443"
	}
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
	if port == "443" {
		if httpsResp, err := dohQuery(dohURL, domain, 65); err == nil {
			_, ech = parseDNS(httpsResp)
		}
	}

	dialer := &net.Dialer{Timeout: 15 * time.Second}
	target := net.JoinHostPort(ip, port)

	if id, ok := utlsID(fingerprint); ok {
		// uTLS：浏览器 JA3/JA4 指纹 + 真 ECH
		cfg := &utls.Config{
			ServerName:                     domain,
			InsecureSkipVerify:             true,
			NextProtos:                     []string{"http/1.1"},
			EncryptedClientHelloConfigList: ech,
		}
		raw, err := dialer.Dial("tcp", target)
		if err != nil {
			return nil, false, fmt.Errorf("dial %s(%s): %w", domain, ip, err)
		}
		// Chrome/Firefox parrot 默认 ALPN 含 h2，服务器会回 HTTP/2 帧；
		// 本节点只解析 HTTP/1.1，故把 ALPN 限制为 http/1.1。
		// 注意：必须用原生 parrot ID（HelloChrome_xxx）而非 HelloCustom，
		// 否则 uTLS 无法正确计算 ECH outer/inner 长度
		// （见 uTLS PR #432: build the inner ClientHello of a custom spec from the spec）。
		// 先取 spec 并改 ALPN，再用 ApplyPreset 装载到 UConn
		spec, serr := utls.UTLSIdToSpec(id)
		if serr != nil {
			raw.Close()
			return nil, false, fmt.Errorf("utls spec %s: %w", domain, serr)
		}
		spec.Extensions = utlsForceALPN(spec.Extensions, []string{"http/1.1"})
		uconn := utls.UClient(raw, cfg, utls.HelloCustom)
		if err := uconn.ApplyPreset(&spec); err != nil {
			raw.Close()
			return nil, false, fmt.Errorf("apply preset %s: %w", domain, err)
		}
		// ApplyPreset 会把 spec 的 ALPN 写回 config（Chrome parrot 默认 h2），
		// 这里强制回 http/1.1（节点只解析 HTTP/1.1）。
		cfg.NextProtos = []string{"http/1.1"}
		uconn.HandshakeState.Hello.AlpnProtocols = []string{"http/1.1"}
		// ApplyPreset 后把 ClientHelloID 改回原生 ID，避免 ECH outer/inner 长度计算失败
		uconn.ClientHelloID = id
		if err := uconn.Handshake(); err != nil {
			raw.Close()
			return nil, false, fmt.Errorf("utls handshake %s(%s): %w", domain, ip, err)
		}
		cs := uconn.ConnectionState()
		log.Printf("[utls] %s handshake ok: ECH=%v alpn=%q version=%x", domain, cs.ECHAccepted, cs.NegotiatedProtocol, cs.Version)
		return uconn, cs.ECHAccepted, nil
	}

	// Go 标准库
	cfg := &tls.Config{
		ServerName:                     domain,
		InsecureSkipVerify:             true,
		NextProtos:                     []string{"http/1.1"},
		EncryptedClientHelloConfigList: ech,
	}
	conn, err := tls.DialWithDialer(dialer, "tcp", target, cfg)
	if err != nil {
		return nil, false, fmt.Errorf("tls dial %s(%s): %w", domain, ip, err)
	}
	accepted := conn.ConnectionState().ECHAccepted
	return conn, accepted, nil
}

// forwardUpstream 把客户端请求用 ECH 转发到目标站，返回原始响应字节
func forwardUpstream(dohURL, fingerprint, method string, t dialTarget, path string, hdr http.Header, body []byte) ([]byte, error) {
	host := t.host
	var conn net.Conn
	var accepted bool
	var err error
	if t.scheme == "http" {
		// http 目标：明文 TCP（无 TLS/ECH），仍经 DoH 用真实 IP
		conn, err = dialPlain(dohURL, host, t.port)
	} else {
		conn, accepted, err = dialECH(dohURL, t, fingerprint)
	}
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	// uTLS + Chrome parrot 协商出 h2（真实浏览器行为），需要用 HTTP/2 发送请求
	if uconn, ok := conn.(*utls.UConn); ok {
		if uconn.ConnectionState().NegotiatedProtocol == "h2" {
			return forwardHTTP2(uconn, method, host, path, hdr, body, accepted, t.port)
		}
	}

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
	if len(raw) < 400 {
		log.Printf("[upstream raw] %s", strings.ReplaceAll(string(raw), "\r\n", " | "))
	}
	if method == "POST" {
		head := raw
		if len(head) > 600 {
			head = head[:600]
		}
		log.Printf("[upstream POST body] %s", strings.ReplaceAll(string(head), "\r\n", " | "))
	}
	return raw, nil
}

// pathOnly 从 path 中取出路径部分（去掉 query）
func pathOnly(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		return path[:i]
	}
	return path
}

// rawQuery 从 path 中取出 query 部分
func rawQuery(path string) string {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		return path[i+1:]
	}
	return ""
}

// forwardHTTP2 在已握手的 uTLS 连接上用 HTTP/2 发请求，返回 HTTP/1.1 格式的原始响应
func forwardHTTP2(uconn *utls.UConn, method, host, path string, hdr http.Header, body []byte, accepted bool, port string) ([]byte, error) {
	t := &http2.Transport{
		DialTLSContext: func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
			// 复用已握手的 uTLS 连接（已含 ECH 与浏览器指纹）
			return uconn, nil
		},
	}
	hostHdr := host
	if port != "" && port != "443" {
		hostHdr = net.JoinHostPort(host, port)
	}
	req := &http.Request{
		Method: method,
		URL:    &url.URL{Scheme: "https", Host: hostHdr, Path: pathOnly(path), RawQuery: rawQuery(path)},
		Host:   hostHdr,
		Header: hdr.Clone(),
		Proto:  "HTTP/2.0",
	}
	if req.Header == nil {
		req.Header = http.Header{}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36")
	if len(body) > 0 {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
	}
	resp, err := t.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("http2 round trip: %w", err)
	}
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("http2 read body: %w", err)
	}
	log.Printf("[upstream h2] %s %s%s echAccepted=%v status=%s resp=%d bytes",
		method, host, path, accepted, resp.Status, len(respBody))

	// 转成 HTTP/1.1 原始响应，便于下游（moli 侧）按 HTTP/1.1 解析
	var out strings.Builder
	fmt.Fprintf(&out, "HTTP/1.1 %s\r\n", resp.Status)
	for k, vv := range resp.Header {
		for _, v := range vv {
			fmt.Fprintf(&out, "%s: %s\r\n", k, v)
		}
	}
	fmt.Fprintf(&out, "Content-Length: %d\r\n", len(respBody))
	fmt.Fprintf(&out, "Connection: close\r\n\r\n")
	out.Write(respBody)
	return []byte(out.String()), nil
}

// ---------------- HTTP 处理 ----------------

// servePlain 处理绝对 URI 正向代理（http/https）：由节点完成抓取并返回响应。
func (ca *localCA) servePlain(w http.ResponseWriter, req *http.Request, target *url.URL) {
	host := target.Hostname()
	port := target.Port()
	if port == "" {
		if target.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	path := target.RequestURI()
	if path == "" || path == "*" {
		path = "/"
	}
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(io.LimitReader(req.Body, 32<<20))
	}
	raw, err := forwardUpstream(ca.dohURL, ca.fingerprint, req.Method, dialTarget{host: host, port: port, scheme: target.Scheme}, path, req.Header, body)
	if err != nil {
		log.Printf("[proxy] fetch failed %s %s: %v", req.Method, target, err)
		http.Error(w, "echmitm fetch failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	log.Printf("[proxy] %s %s -> %d bytes", req.Method, target, len(raw))

	// 解析上游响应后按 HTTP 语义回写（chunked 解码、Content-Length 重置）。
	if br, rerr := http.ReadResponse(bufio.NewReader(bytes.NewReader(raw)), req); rerr == nil {
		defer br.Body.Close()
		bodyBytes, _ := io.ReadAll(br.Body)
		for k, vv := range br.Header {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
		w.Header().Del("Content-Length")
		w.Header().Set("X-EchProxy", "1")
		w.WriteHeader(br.StatusCode)
		w.Write(bodyBytes)
		return
	}
	// 解析失败时原样透传
	w.Header().Set("X-EchProxy", "raw")
	w.WriteHeader(http.StatusOK)
	w.Write(raw)
}

func (ca *localCA) serve(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)

	req, err := http.ReadRequest(br)
	if err != nil {
		log.Printf("[mitm] read request: %v", err)
		return
	}

	// 管理端点
	if req.Method == http.MethodGet && req.URL.Path == "/healthz" {
		info := map[string]any{
			"ok": true, "fingerprint": ca.fingerprint,
			"uptime_sec": int64(time.Since(ca.startedAt).Seconds()),
			"doh":        ca.dohURL,
		}
		out, _ := json.Marshal(info)
		fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(out), out)
		return
	}
	if req.Method == http.MethodGet && req.URL.Path == "/ca.pem" {
		header := "HTTP/1.1 200 OK\r\nContent-Type: application/x-pem-file\r\nContent-Length: " +
			fmt.Sprint(len(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.der}))) +
			"\r\nConnection: close\r\n\r\n"
		conn.Write([]byte(header))
		conn.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.der}))
		return
	}

	// 绝对 URI 正向代理（http/https）：客户端发完整 URL，节点内部抓取并返回
	if req.URL.IsAbs() && (req.URL.Scheme == "http" || req.URL.Scheme == "https") {
		// 用 httptest 风格的 ResponseWriter 适配 servePlain
		ca.servePlain(&plainResponseWriter{conn: conn}, req, req.URL)
		return
	}

	if req.Method != "CONNECT" {
		log.Printf("[mitm] unsupported method %s", req.Method)
		return
	}
	host := req.URL.Hostname()
	port := req.URL.Port()
	if host == "" {
		host = req.Host
		if h, p, err := net.SplitHostPort(host); err == nil {
			host = h
			if port == "" {
				port = p
			}
		}
	}
	if port == "" {
		port = "443"
	}
	log.Printf("[mitm] CONNECT %s:%s", host, port)

	if _, err := conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		return
	}

	leaf, err := ca.leaf(host)
	if err != nil {
		log.Printf("[mitm] mint cert: %v", err)
		return
	}
	// 只有 443 目标的 TLS 终结需要证书；非 443 仍终结以保持代理语义一致（证书按 host 签发）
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
		raw, err := forwardUpstream(ca.dohURL, ca.fingerprint, creq.Method, dialTarget{host: host, port: port}, path, creq.Header, body)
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

// plainResponseWriter 把 http.ResponseWriter 适配到裸 net.Conn（写状态行+头+体）
type plainResponseWriter struct {
	conn   net.Conn
	header http.Header
	code   int
}

func (p *plainResponseWriter) Header() http.Header {
	if p.header == nil {
		p.header = http.Header{}
	}
	return p.header
}

func (p *plainResponseWriter) WriteHeader(code int) { p.code = code }

func (p *plainResponseWriter) Write(b []byte) (int, error) {
	if p.code == 0 {
		p.code = 200
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "HTTP/1.1 %d %s\r\n", p.code, http.StatusText(p.code))
	for k, vv := range p.header {
		for _, v := range vv {
			fmt.Fprintf(&sb, "%s: %s\r\n", k, v)
		}
	}
	sb.WriteString("\r\n")
	if _, err := p.conn.Write([]byte(sb.String())); err != nil {
		return 0, err
	}
	return p.conn.Write(b)
}

// Run 启动 ECH 出口节点，阻塞运行
func Run(cfg Config) error {
	ca, err := loadOrCreateCA(cfg.CAPath, caKeyPath(cfg), cfg.DoHURL, cfg.Fingerprint)
	if err != nil {
		return fmt.Errorf("ca: %w", err)
	}

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	log.Printf("echmitm listening on %s (DoH: %s, fingerprint: %s)", cfg.ListenAddr, cfg.DoHURL, cfg.Fingerprint)
	for {
		c, err := ln.Accept()
		if err != nil {
			continue
		}
		go ca.serve(c)
	}
}
