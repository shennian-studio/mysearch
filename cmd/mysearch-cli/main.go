// mysearch-cli 面向 AI Agent 的统一命令行入口。
//
// 特点：
//   - 一个二进制覆盖 HTTP API 全部端点 + MCP 协议调用
//   - 默认输出 JSON（AI 友好，可管道给 jq / 解析器）；--pretty 输出缩进
//   - 统一错误输出：{"error": "...", "hint": "..."}，退出码非 0
//   - 无需本地服务也能用部分子命令（config/backup/fetch 直接读本地资源）
//
// 用法:
//
//	mysearch-cli <command> [flags]
//	mysearch-cli help          # 列出全部命令
//	mysearch-cli help <cmd>    # 查看某命令的详细说明
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// version 由构建时 -ldflags 注入
var version = "dev"

// exitError 携带退出码与提示的结构化错误
type exitError struct {
	Code int
	Err  string
	Hint string
}

func (e *exitError) Error() string { return e.Err }

// fail 退出并输出结构化错误（hint 可选）
func fail(code int, format string, args ...any) {
	e := &exitError{Code: code, Err: fmt.Sprintf(format, args...)}
	panic(e)
}

// failHint 带提示的退出
func failHint(code int, msg, hint string) {
	e := &exitError{Code: code, Err: msg, Hint: hint}
	panic(e)
}

// global 全局参数
type global struct {
	baseURL string
	token   string
	pretty  bool
	timeout int
}

// command 命令定义
type command struct {
	Name    string
	Usage   string
	Short   string
	Run     func(g *global, args []string)
	Aliases []string
}

var commands []*command

func register(c *command) {
	commands = append(commands, c)
}

func findCommand(name string) *command {
	for _, c := range commands {
		if c.Name == name {
			return c
		}
		for _, a := range c.Aliases {
			if a == name {
				return c
			}
		}
	}
	return nil
}

func main() {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*exitError); ok {
				out := map[string]any{"error": e.Err}
				if e.Hint != "" {
					out["hint"] = e.Hint
				}
				b, _ := json.Marshal(out)
				fmt.Fprintln(os.Stderr, string(b))
				os.Exit(e.Code)
			}
			panic(r)
		}
	}()

	args := os.Args[1:]
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		if len(args) > 1 {
			showCommandHelp(args[1])
			return
		}
		showHelp()
		return
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Printf("mysearch-cli %s\n", version)
		return
	}

	// 全局 flag 必须在子命令之前解析
	g, rest, err := parseGlobals(args)
	if err != nil {
		fail(2, "%v", err)
	}
	if len(rest) == 0 {
		failHint(2, "缺少命令", "运行 mysearch-cli help 查看全部命令")
	}

	cmd := findCommand(rest[0])
	if cmd == nil {
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", rest[0])
		showHelp()
		os.Exit(2)
	}
	cmd.Run(g, rest[1:])
}

// parseGlobals 解析全局 flag（必须在子命令名之前）
func parseGlobals(args []string) (*global, []string, error) {
	g := &global{
		baseURL: envOr("MYSEARCH_URL", "http://127.0.0.1:8788"),
		token:   os.Getenv("MYSEARCH_TOKEN"),
		timeout: 120,
	}
	i := 0
	for i < len(args) {
		a := args[i]
		switch {
		case a == "--base-url":
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("--base-url 需要值")
			}
			g.baseURL = args[i+1]
			i += 2
		case strings.HasPrefix(a, "--base-url="):
			g.baseURL = strings.TrimPrefix(a, "--base-url=")
			i++
		case a == "--token":
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("--token 需要值")
			}
			g.token = args[i+1]
			i += 2
		case strings.HasPrefix(a, "--token="):
			g.token = strings.TrimPrefix(a, "--token=")
			i++
		case a == "--pretty":
			g.pretty = true
			i++
		case a == "--timeout":
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("--timeout 需要值")
			}
			n, err := parseInt(args[i+1])
			if err != nil {
				return nil, nil, fmt.Errorf("--timeout 非法: %v", err)
			}
			g.timeout = n
			i += 2
		case strings.HasPrefix(a, "--timeout="):
			n, err := parseInt(strings.TrimPrefix(a, "--timeout="))
			if err != nil {
				return nil, nil, fmt.Errorf("--timeout 非法: %v", err)
			}
			g.timeout = n
			i++
		default:
			return g, args[i:], nil
		}
	}
	return g, nil, nil
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func showHelp() {
	fmt.Printf("mysearch-cli %s — 面向 AI 的 mysearch 命令行入口\n\n", version)
	fmt.Println("用法: mysearch-cli [--base-url URL] [--token TOKEN] [--pretty] <command> [args]")
	fmt.Println("环境变量: MYSEARCH_URL（默认 http://127.0.0.1:8788）、MYSEARCH_TOKEN")
	fmt.Println()
	fmt.Println("命令:")
	names := make([]*command, len(commands))
	copy(names, commands)
	sort.Slice(names, func(i, j int) bool { return names[i].Name < names[j].Name })
	for _, c := range names {
		fmt.Printf("  %-18s %s\n", c.Name, c.Short)
	}
	fmt.Println()
	fmt.Println("查看详情: mysearch-cli help <command>")
}

func showCommandHelp(name string) {
	c := findCommand(name)
	if c == nil {
		fmt.Fprintf(os.Stderr, "未知命令: %s\n", name)
		os.Exit(2)
	}
	fmt.Printf("%s — %s\n\n", c.Name, c.Short)
	fmt.Println(c.Usage)
	if len(c.Aliases) > 0 {
		fmt.Printf("\n别名: %s\n", strings.Join(c.Aliases, ", "))
	}
}

// parseInt 解析整数（避免为一个小函数引入 strconv 之外依赖）
func parseInt(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, fmt.Errorf("空值")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("非数字: %q", s)
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}
