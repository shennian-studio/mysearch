// mysearch-fetch 示例/调试工具：用 moli 真浏览器抓取一个 URL 的正文并打印（只抓不存）。
// 用法:
//
//	mysearch-fetch <url> [--wait=10s] [--bin=moli] [--proxy=http://...] [--ca-cert=...]
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"mysearch/internal/moli"
	"mysearch/internal/webfetch"
)

// options 抓取参数（与命令行 flag 一一对应，便于测试）。
type options struct {
	wait   time.Duration
	bin    string
	proxy  string
	caCert string
	chars  int
}

func main() {
	var o options
	flag.DurationVar(&o.wait, "wait", 10*time.Second, "页面等待")
	flag.StringVar(&o.bin, "bin", "", "moli 二进制路径（默认 PATH 的 moli）")
	flag.StringVar(&o.proxy, "proxy", "", "代理 URL（如 echproxy http://127.0.0.1:10090）")
	flag.StringVar(&o.caCert, "ca-cert", "", "本地 CA 路径（echproxy 用）")
	flag.IntVar(&o.chars, "chars", 600, "打印正文前 N 字符")
	flag.Parse()

	if flag.NArg() < 1 {
		log.Fatalf("用法: %s <url> [--wait=10s] [--bin=moli] [--proxy=...] [--ca-cert=...]", os.Args[0])
	}
	if err := run(os.Stdout, flag.Arg(0), o); err != nil {
		log.Fatalf("webfetch 失败: %v", err)
	}
}

// extractFn 抓取函数（可替换，测试注入 fake 避免真实 moli/网络）。
var extractFn = webfetch.Extract

// run 抓取并打印（可测：注入 fetch 函数避免真实网络）。
func run(w io.Writer, url string, o options) error {
	fmt.Fprintln(w, "==> moli 抓取:", url)
	res, err := extractFn(o.bin, url, moli.Opts{
		Wait: o.wait, Proxy: o.proxy, CACert: o.caCert,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "==> 标题: %s\n", res.Title)
	fmt.Fprintf(w, "==> HTML: %d 字节, 正文: %d 字符\n\n", res.HTMLLen, res.TextLen)
	runes := []rune(res.Text)
	if o.chars > 0 && len(runes) > o.chars {
		runes = runes[:o.chars]
	}
	fmt.Fprintln(w, string(runes))
	fmt.Fprintln(w, "\n...")
	return nil
}
