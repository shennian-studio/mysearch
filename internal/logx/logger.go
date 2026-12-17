// Package logx 提供 mysearch 的轻量 JSONL 日志。
// 两个流：
//   - search.log  搜索请求日志（query/provider/状态码/耗时）
//   - system.log  系统/错误日志（启动、配置变更、同步、异常）
//
// 每行一个 JSON 对象，无第三方依赖。级别过滤：silent < error < warn < info < debug。
package logx

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Level 日志级别（数字越大越详细）
type Level int

const (
	Silent Level = 0
	Error  Level = 1
	Warn   Level = 2
	Info   Level = 3
	Debug  Level = 4
)

// ParseLevel 从配置字符串解析级别，未知值回退 info。
func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "silent":
		return Silent
	case "error":
		return Error
	case "warn", "warning":
		return Warn
	case "debug":
		return Debug
	default:
		return Info
	}
}

func (l Level) String() string {
	switch l {
	case Silent:
		return "silent"
	case Error:
		return "error"
	case Warn:
		return "warn"
	case Info:
		return "info"
	case Debug:
		return "debug"
	default:
		return "info"
	}
}

// Entry 日志行（JSON 结构，前端直接读）
type Entry struct {
	Time   string         `json:"time"`  // RFC3339（本地时区）
	Level  string         `json:"level"` // error|warn|info|debug
	File   string         `json:"file"`  // search|system
	Msg    string         `json:"msg,omitempty"`
	Query  string         `json:"query,omitempty"`
	Field  map[string]any `json:"-"`
	Fields map[string]any `json:"fields,omitempty"`
}

// Logger JSONL 日志器（并发安全）
type Logger struct {
	mu    sync.Mutex
	dir   string
	level Level
}

// New 创建日志器，目录会自动创建。
func New(dir string) *Logger {
	_ = os.MkdirAll(dir, 0o755)
	return &Logger{dir: dir, level: Info}
}

// SetLevel 设置全局过滤级别
func (l *Logger) SetLevel(lv Level) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = lv
}

// Level 当前级别
func (l *Logger) Level() Level {
	if l == nil {
		return Info
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.level
}

func (l *Logger) path(file string) string {
	return filepath.Join(l.dir, file+".log")
}

func (l *Logger) write(file string, lv Level, msg string, kv map[string]any) {
	if l == nil || lv > l.Level() {
		return
	}
	fields := map[string]any{}
	for k, v := range kv {
		fields[k] = v
	}
	entry := Entry{
		Time:   time.Now().Format(time.RFC3339),
		Level:  lv.String(),
		File:   file,
		Msg:    msg,
		Fields: fields,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(l.path(file), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}

// Search 记一条搜索请求日志（search.log）
func (l *Logger) Search(query, provider string, status int, ms int64, errMsg string) {
	if l == nil {
		return
	}
	kv := map[string]any{"provider": provider, "status": status, "ms": ms}
	if errMsg != "" {
		kv["error"] = errMsg
	}
	l.writeSearch(query, kv)
}

// writeSearch 写搜索日志：query 进 Entry.Query 字段（前端按 query 字段展示）。
func (l *Logger) writeSearch(query string, kv map[string]any) {
	if l == nil || Info > l.Level() {
		return
	}
	fields := map[string]any{}
	for k, v := range kv {
		fields[k] = v
	}
	entry := Entry{
		Time:   time.Now().Format(time.RFC3339),
		Level:  Info.String(),
		File:   "search",
		Msg:    query,
		Query:  query,
		Fields: fields,
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(l.path("search"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()
}

// System 记一条系统日志（system.log）
func (l *Logger) System(lv Level, msg string, kv map[string]any) {
	if l == nil {
		return
	}
	l.write("system", lv, msg, kv)
}

// Files 已有日志文件
func (l *Logger) Files() []string {
	if l == nil {
		return nil
	}
	ents, _ := os.ReadDir(l.dir)
	var out []string
	for _, e := range ents {
		name := e.Name()
		if strings.HasSuffix(name, ".log") && !e.IsDir() {
			out = append(out, strings.TrimSuffix(name, ".log"))
		}
	}
	sort.Strings(out)
	return out
}

// Tail 读某日志文件最后 n 行（n<=0 默认 200）。
func (l *Logger) Tail(file string, n int) ([]Entry, bool) {
	if l == nil {
		return nil, false
	}
	if n <= 0 {
		n = 200
	}
	b, err := os.ReadFile(l.path(file))
	if err != nil {
		return nil, false
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := make([]Entry, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(ln), &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, true
}

// Clear 清空某日志文件（file=="all" 清空全部）
func (l *Logger) Clear(file string) error {
	if l == nil {
		return fmt.Errorf("logger nil")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if file == "all" {
		for _, f := range l.Files() {
			_ = os.WriteFile(l.path(f), nil, 0o644)
		}
		return nil
	}
	return os.WriteFile(l.path(file), nil, 0o644)
}
