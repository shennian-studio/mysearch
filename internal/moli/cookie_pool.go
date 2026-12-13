// Package moli 提供 moli 无头浏览器 CLI 的调用封装。
//
// CookiePool 参考 searxng 按 engine 缓存 session/cookie 的模式（searx/engines/tiger.py
// CACHE.set/get("session", expire=...)）：moli 是一次性 CLI 进程不保留 cookie，
// 故在 Go 侧按“域名+出口模式”维护一个内存 cookie 池：
//
//   - 抓取前：若池中有该 key 的 cookie，带上 --header "Cookie: ..."
//   - 遇挑战页：纯 HTTP 过挑战拿新 cookie，写入池，再带新 cookie 重取 moli
//   - 失效时：从池中删除，下次重新获取
package moli

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Cookie 条目：cookie 字符串 + 过期时间
type cookieEntry struct {
	Cookie  string    `json:"cookie"`
	Expires time.Time `json:"expires"`
}

// CookiePool 按 key 缓存 cookie 字符串，并发安全。
type CookiePool struct {
	mu   sync.RWMutex
	data map[string]cookieEntry
}

// NewCookiePool 创建一个空的 cookie 池。
func NewCookiePool() *CookiePool {
	return &CookiePool{data: make(map[string]cookieEntry)}
}

// Get 返回 key 对应的 cookie 字符串；若不存在或已过期返回 ("", false)。
func (p *CookiePool) Get(key string) (string, bool) {
	p.mu.RLock()
	e, ok := p.data[key]
	p.mu.RUnlock()
	if !ok {
		return "", false
	}
	if !e.Expires.IsZero() && time.Now().After(e.Expires) {
		return "", false
	}
	return e.Cookie, true
}

// Set 将 cookie 字符串写入池。ttl <= 0 表示不过期。
func (p *CookiePool) Set(key, cookie string, ttl time.Duration) {
	var expires time.Time
	if ttl > 0 {
		expires = time.Now().Add(ttl)
	}
	p.mu.Lock()
	p.data[key] = cookieEntry{Cookie: cookie, Expires: expires}
	p.mu.Unlock()
}

// Delete 从池中移除 key。
func (p *CookiePool) Delete(key string) {
	p.mu.Lock()
	delete(p.data, key)
	p.mu.Unlock()
}

// Save 将池内全部 cookie 持久化到 path（JSON 格式）。
func (p *CookiePool) Save(path string) error {
	p.mu.RLock()
	data := make(map[string]cookieEntry, len(p.data))
	for k, v := range p.data {
		data[k] = v
	}
	p.mu.RUnlock()

	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// Load 从 path 读取 cookie 并合并到池中（不覆盖已存在的未过期条目）。
func (p *CookiePool) Load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var data map[string]cookieEntry
	if err := json.Unmarshal(b, &data); err != nil {
		return err
	}
	p.mu.Lock()
	for k, v := range data {
		if _, ok := p.data[k]; !ok {
			p.data[k] = v
		}
	}
	p.mu.Unlock()
	return nil
}

// 全局默认 cookie 池，供 searxngmoli 等 moli 源共享使用。
var DefaultCookiePool = NewCookiePool()
