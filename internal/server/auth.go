package server

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// authMiddleware Bearer 令牌校验。
//
// 规则：
//   - 未配置任何令牌 → 不拦截（向后兼容；但此时 EffectiveBind 会把服务收回 127.0.0.1）
//   - 配置了令牌 → 所有 /api/* 与 /mcp 必须携带 Authorization: Bearer <token>
//   - 豁免：/healthz（存活探针，systemd/K8s 需要无认证可达）
//   - 允许通过 X-Mysearch-Token 头替代 Authorization（某些 MCP 客户端不便改头）
//
// 失败一律 401 + JSON，绝不泄露"token 是否存在/长度"等信息。
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authRequired(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if !s.cfg.AuthEnabled() {
			next.ServeHTTP(w, r)
			return
		}
		candidate := extractToken(r)
		if candidate == "" {
			s.countAuthFailure()
			w.Header().Set("WWW-Authenticate", `Bearer realm="mysearch"`)
			jsonResp(w, http.StatusUnauthorized, map[string]any{
				"error": "missing bearer token",
				"hint":  "发送 Authorization: Bearer <token>（或 X-Mysearch-Token 头）",
			})
			return
		}
		if !s.cfg.TokenValid(candidate) {
			s.countAuthFailure()
			w.Header().Set("WWW-Authenticate", `Bearer realm="mysearch"`)
			jsonResp(w, http.StatusUnauthorized, map[string]any{
				"error": "invalid bearer token",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authRequired 判断该路径是否需要鉴权。
func (s *Server) authRequired(path string) bool {
	// 存活探针豁免（systemd/K8s/负载均衡健康检查）
	if path == "/healthz" {
		return false
	}
	// API 与 MCP 需要鉴权；静态资源（前端壳子）不拦，
	// 前端拿到 401 后会弹出令牌输入框，不存在"白屏看不到登录"的问题。
	return strings.HasPrefix(path, "/api/") || path == "/mcp"
}

// extractToken 从请求中提取令牌（Authorization 优先，其次 X-Mysearch-Token）。
func extractToken(r *http.Request) string {
	if h := r.Header.Get("Authorization"); h != "" {
		// Bearer <token>（大小写不敏感按标准只认 Bearer，这里宽松匹配）
		if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
			return strings.TrimSpace(h[7:])
		}
		return ""
	}
	if h := r.Header.Get("X-Mysearch-Token"); h != "" {
		return strings.TrimSpace(h)
	}
	// 允许 ?token= 传参（浏览器直接访问/部分 MCP 客户端）；仅 GET/HEAD 允许，
	// 避免令牌进 URL 被日志与 Referer 记录。
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		if t := strings.TrimSpace(r.URL.Query().Get("token")); t != "" {
			return t
		}
	}
	return ""
}

// countAuthFailure 记录鉴权失败次数（可观测：被爆破能看见）。
func (s *Server) countAuthFailure() {
	if s.gw != nil && s.gw.monitor != nil {
		s.gw.monitor.RecordAuthFailure()
	}
}

// tokensEqual 常量时间比较两个令牌（供中间件外的场景使用）。
func tokensEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
