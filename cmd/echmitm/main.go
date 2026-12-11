// Command echmitm 启动 ECH 出口节点：TLS 终结 + DoH 解析 + ECH 重发。
//
// 用法：
//
//	echmitm -listen 127.0.0.1:10090 -doh https://edge.1molchuan.top/linuxdo -ca /tmp/echmitm/ca.pem
//
// 浏览器（moli）使用：
//
//	moli fetch --http-proxy http://127.0.0.1:10090 --ca-cert /tmp/echmitm/ca.pem <url>
//
// 原理见 docs/ECH-出口节点-moli方案.md
package main

import (
	"flag"
	"log"

	"mysearch/internal/echmitm"
)

func main() {
	cfg := echmitm.DefaultConfig()
	flag.StringVar(&cfg.ListenAddr, "listen", cfg.ListenAddr, "监听地址")
	flag.StringVar(&cfg.DoHURL, "doh", cfg.DoHURL, "DoH 端点（RFC 8484）")
	flag.StringVar(&cfg.CAPath, "ca", cfg.CAPath, "本地 CA 证书输出路径（供浏览器 --ca-cert 信任）")
	flag.StringVar(&cfg.Fingerprint, "fingerprint", cfg.Fingerprint, "上游 TLS 指纹: stdlib | chrome | firefox")
	flag.Parse()

	log.Fatal(echmitm.Run(cfg))
}
