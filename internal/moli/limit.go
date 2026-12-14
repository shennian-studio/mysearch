// Package moli 的全局并发限流。
//
// 设计依据 docs/moli调研结论-自用定位.md：不需要常驻浏览器池，每次抓取起一个
// moli fetch 一次性进程（峰值 ~85MB，用完即退），**唯一要控的是并发上限**，防止
// 大并发时内存尖峰。所有抓取入口（FetchHTML / FetchHTMLOpts / FetchWithCookie）最终
// 都走 FetchHTMLOpts，在这里统一加信号量。
//
// <=0 表示不限制；启动时从 config.moli.maxConcurrent 读取（见 main.go）。
package moli

import "sync"

// maxConcurrentSem 控制 moli 同时抓取的进程数。nil = 不限制。
var maxConcurrentSem chan struct{}
var maxConcurrentMu sync.Mutex
var maxConcurrentVal int // 快照，供 status 页读取

// SetMaxConcurrent 设置全局并发上限。应在进程启动时从配置读取一次调用。
func SetMaxConcurrent(n int) {
	maxConcurrentMu.Lock()
	defer maxConcurrentMu.Unlock()
	maxConcurrentVal = n
	if n > 0 {
		maxConcurrentSem = make(chan struct{}, n)
	} else {
		maxConcurrentSem = nil
	}
}

// MaxConcurrent 返回当前配置的上限（<=0 表示不限制）。
func MaxConcurrent() int {
	maxConcurrentMu.Lock()
	defer maxConcurrentMu.Unlock()
	return maxConcurrentVal
}

// acquire 获取一个并发名额，无上限时直接返回。
func acquire() {
	maxConcurrentMu.Lock()
	sem := maxConcurrentSem
	maxConcurrentMu.Unlock()
	if sem != nil {
		sem <- struct{}{}
	}
}

// release 释放一个并发名额，无上限时直接返回。
func release() {
	maxConcurrentMu.Lock()
	sem := maxConcurrentSem
	maxConcurrentMu.Unlock()
	if sem != nil {
		<-sem
	}
}
