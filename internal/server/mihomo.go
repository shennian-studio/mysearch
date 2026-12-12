package server

// mihomo 导入：从 mihomo 的 config.yaml 里读出 listeners（真实会开的端口），
// 生成/更新 mysearch 的代理池。不解析订阅、不生成 listeners、不改 mihomo 配置。
//
// 两种来源：
//   1) 本机：直接读本机 config.yaml（默认 /etc/mihomo/config.yaml，可覆盖）
//   2) 配置文件：用户把另一台机器的 config.yaml 内容粘贴/上传进来
//
// 只返回解析结果，不回传原始文件内容，避免泄露配置里的密钥。

import (
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Listener 一条 inbound：mihomo 配置里 listeners: 块的一个元素
type Listener struct {
	Name      string `json:"name"`
	Port      int    `json:"port"`
	Node      string `json:"node"` // proxy: 引用的节点/组名
	Type      string `json:"type"`
	Listening bool   `json:"listening"` // 仅本机模式填充：127.0.0.1:port 是否在监听
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

var reListenerPort = regexp.MustCompile(`^([0-9]+)$`)

// ParseListeners 解析 config.yaml 文本里的 listeners: 块。
// 支持块式 `- name:` 写法（mihomo 生成格式），忽略其他块。
func ParseListeners(content string) []Listener {
	var out []Listener
	var cur *Listener
	flush := func() {
		if cur != nil && cur.Port > 0 {
			out = append(out, *cur)
		}
		cur = nil
	}
	in := false
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if !in {
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") && strings.HasPrefix(trimmed, "listeners:") {
				in = true
			}
			continue
		}
		if trimmed == "" {
			continue
		}
		// 顶层新键，listeners 块结束
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") && !strings.HasPrefix(trimmed, "-") {
			break
		}
		switch {
		case strings.HasPrefix(trimmed, "- name:"):
			flush()
			cur = &Listener{Name: unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:")))}
		case strings.HasPrefix(trimmed, "name:"):
			if cur == nil {
				cur = &Listener{}
			}
			cur.Name = unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "name:")))
		case cur != nil && strings.HasPrefix(trimmed, "type:"):
			cur.Type = unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "type:")))
		case cur != nil && strings.HasPrefix(trimmed, "port:"):
			v := unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "port:")))
			if reListenerPort.MatchString(v) {
				cur.Port, _ = strconv.Atoi(v)
			}
		case cur != nil && strings.HasPrefix(trimmed, "proxy:"):
			cur.Node = unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "proxy:")))
		}
	}
	flush()
	return out
}

// localListening 探测本机端口是否有进程监听（TCP connect）
func localListening(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// readMihomoConfig 读本机 mihomo 配置。限制 4MB、必须 .yaml/.yml、只返回内容给解析用。
func readMihomoConfig(path string) ([]byte, error) {
	ext := strings.ToLower(path[strings.LastIndex(path, ".")+1:])
	if path == "" || (ext != "yaml" && ext != "yml") {
		return nil, fmt.Errorf("只支持 .yaml/.yml 文件")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > 4<<20 {
		return nil, fmt.Errorf("文件太大（>4MB）")
	}
	return os.ReadFile(path)
}

// sanitizePoolName 池名：保留中英文与数字，其余折叠为 _，限长 48
func sanitizePoolName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '_' || r == '-':
			b.WriteRune(r)
		default:
			if r >= 0x2E80 { // CJK 及以后
				b.WriteRune(r)
			} else {
				b.WriteByte('_')
			}
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" {
		name = "pool"
	}
	rs := []rune(name)
	if len(rs) > 48 {
		name = string(rs[:48])
	}
	return name
}
