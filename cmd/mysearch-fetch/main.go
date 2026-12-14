// mysearch-fetch 示例/调试工具：用 moli 真浏览器抓取一个 URL 的正文并打印（只抓不存）。
// 用法:
//
//	mysearch-fetch <url> [--wait=10s] [--bin=moli] [--proxy=http://...] [--ca-cert=...]
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"mysearch/internal/moli"
	"mysearch/internal/webfetch"
)

func main() {
	wait := flag.Duration("wait", 10*time.Second, "页面等待")
	bin := flag.String("bin", "", "moli 二进制路径（默认 PATH 的 moli）")
	proxy := flag.String("proxy", "", "代理 URL（如 echproxy http://127.0.0.1:10090）")
	caCert := flag.String("ca-cert", "", "本地 CA 路径（echproxy 用）")
	chars := flag.Int("chars", 600, "打印正文前 N 字符")
	flag.Parse()

	if flag.NArg() < 1 {
		log.Fatalf("用法: %s <url> [--wait=10s] [--bin=moli] [--proxy=...] [--ca-cert=...]", os.Args[0])
	}
	url := flag.Arg(0)

	fmt.Println("==> moli 抓取:", url)
	res, err := webfetch.Extract(*bin, url, moli.Opts{
		Wait: *wait, Proxy: *proxy, CACert: *caCert,
	})
	if err != nil {
		log.Fatalf("webfetch 失败: %v", err)
	}
	fmt.Printf("==> 标题: %s\n", res.Title)
	fmt.Printf("==> HTML: %d 字节, 正文: %d 字符\n\n", res.HTMLLen, res.TextLen)
	runes := []rune(res.Text)
	if len(runes) > *chars {
		runes = runes[:*chars]
	}
	fmt.Println(string(runes))
	fmt.Println("\n...")
}
