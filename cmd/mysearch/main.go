// mysearch：JSON-first、带记忆层的多 provider 元搜索网关。
// 单二进制部署，React 前端通过 embed 内嵌。
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"mysearch/internal/backup"
	"mysearch/internal/config"
	"mysearch/internal/logx"
	"mysearch/internal/moli"
	"mysearch/internal/monitor"
	"mysearch/internal/searchlib"
	"mysearch/internal/server"
	"time"
)

//go:embed web
var webFS embed.FS

// version 构建版本，发行时 go build -ldflags "-X main.version=vX.Y.Z" 注入
var version = "dev"

// resolveLibPath 解析搜索库路径：相对路径按配置文件所在目录解析，最终返回绝对路径。
// 规则：
//   - 绝对路径 → 原样返回
//   - 相对路径 → 相对于配置文件所在目录（不是进程 cwd，避免"从哪启动决定库在哪"的坑）
func resolveLibPath(dbPath, cfgPath string) string {
	if dbPath == "" {
		dbPath = "search_lib.db"
	}
	if !filepath.IsAbs(dbPath) {
		dbPath = filepath.Join(filepath.Dir(cfgPath), dbPath)
	}
	if abs, err := filepath.Abs(dbPath); err == nil {
		return abs
	}
	return dbPath
}

func main() {
	cfgPath := flag.String("config", "config.json", "config file path")
	port := flag.Int("port", 0, "override port")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	config.Set(cfg) // moli.Fetch 等读取当前 mode/URL
	if *port > 0 {
		cfg.Port = *port
	}
	config.EnsureDefaultTemplates(cfg, *cfgPath)

	// 配置校验：错误直接退出（避免带病运行），警告打印出来
	if v := cfg.Validate(); !v.OK() {
		log.Fatalf("配置校验失败（%s）:\n  - %s", *cfgPath, strings.Join(v.Errors, "\n  - "))
	} else if len(v.Warns) > 0 {
		log.Printf("配置警告（%s）:\n  - %s", *cfgPath, strings.Join(v.Warns, "\n  - "))
	}

	// 搜索库（自建搜索库，轻量摘要，不存全文；9router 命名风格）
	libDbPath := resolveLibPath(cfg.Memory.DBPath, *cfgPath)
	cfg.Memory.DBPath = libDbPath
	if err := os.MkdirAll(filepath.Dir(libDbPath), 0o755); err != nil {
		log.Fatalf("mkdir data: %v", err)
	}
	libStore, err := searchlib.New(libDbPath)
	if err != nil {
		log.Fatalf("open search lib: %v", err)
	}
	defer libStore.Close()
	// 检索排序算法：公开配置选名字 + 参数（无魔法；加自定义算法 = 注册 Ranker 工厂 + 配置选名）
	libStore.SetRanker(server.BuildRanker(cfg.Search))
	libSvc := searchlib.NewService(libStore)

	// Cookie 池持久化（data/cookies.json）：进程重启后 cookie 不丢失，
	// 避免每次重启都重新过 Anubis 挑战或重新获取 vqd。
	cookiesPath := filepath.Join(filepath.Dir(libDbPath), "cookies.json")
	if err := moli.DefaultCookiePool.Load(cookiesPath); err != nil {
		log.Printf("加载 cookie 池失败（忽略）: %v", err)
	}
	defer func() {
		if err := moli.DefaultCookiePool.Save(cookiesPath); err != nil {
			log.Printf("保存 cookie 池失败（忽略）: %v", err)
		}
	}()

	// moli 全局并发上限（每次抓取起一次性进程，峰值 ~85MB；信号量防大并发内存尖峰）。
	// <=0 表示不限制；默认 4。
	moli.SetMaxConcurrent(cfg.Moli.MaxConcurrent)
	log.Printf("moli maxConcurrent=%d", moli.MaxConcurrent())

	// 监控（请求计数 + 状态块 + 进程内存），持久化到 data/counters.json
	countersPath := filepath.Join(filepath.Dir(libDbPath), "counters.json")
	mon := monitor.New(countersPath, 10, 20) // 20 格 × 10 分钟，照搬 myrelay
	gw := server.NewGateway(cfg, mon, libSvc)
	// 健康/冷却持久化：重启后保留冷却与失败计数（被封引擎不因重启复活）
	healthPath := filepath.Join(filepath.Dir(libDbPath), "health.json")
	gw.SetHealthPath(healthPath)
	gw.LoadHealth()

	// 内嵌前端：webFS 根是 web/，取 web/dist 子目录
	var web fs.FS
	if sub, err := fs.Sub(webFS, "web/dist"); err == nil {
		web = sub
	}
	// 日志器：相对目录相对 config 文件所在目录解析
	logDir := cfg.Log.Dir
	if !filepath.IsAbs(logDir) {
		logDir = filepath.Join(filepath.Dir(*cfgPath), logDir)
	}
	logger := logx.New(logDir)
	logger.SetLevel(logx.ParseLevel(cfg.Log.Level))
	server.BuildVersion = version

	// fail-safe：配置了令牌却监听所有网卡 = 认证形同虚设（局域网任意主机可打）。
	// 这种情况下收回回环地址并明确告警；要对外提供服务请用反向代理或显式
	// allowUnauthenticated（表示前置代理已负责认证）。
	bind, downgraded := cfg.EffectiveBind()
	if downgraded {
		logger.System(logx.Warn, "token 已配置但监听所有网卡，已收回 127.0.0.1",
			map[string]any{"configured_bind": cfg.Bind, "effective_bind": bind})
	}
	cfg.Bind = bind

	// 配置文件含令牌时权限应收紧（其他用户可读 = 令牌泄露）
	if cfg.AuthEnabled() {
		if fi, err := os.Stat(*cfgPath); err == nil {
			if perm := fi.Mode().Perm(); perm&0o077 != 0 {
				logger.System(logx.Warn, "配置文件含访问令牌但权限过宽，建议 chmod 600",
					map[string]any{"path": *cfgPath, "mode": fmt.Sprintf("%04o", perm)})
			}
		}
	}

	srv := server.New(cfg, gw, web, logger)
	srv.SetConfigPath(*cfgPath)
	srv.InitRateLimit()
	logger.System(logx.Info, "mysearch started", map[string]any{
		"bind": cfg.Bind, "port": cfg.Port, "pid": os.Getpid(),
		"auth": cfg.AuthEnabled(),
	})

	// serve（cdp）模式：起常驻 serve（cookie 落盘 --cookie-jar 复用）+ 监控 goroutine（tab/内存施限）。
	// cli 模式跳过（每次 fetch 一次性进程，无常驻）。
	if cfg.Moli.Mode == "cdp" {
		if err := srv.MoliServe().Start(); err != nil {
			logger.System(logx.Warn, "moli serve 启动失败（可 /api/moli/control 重试）", map[string]any{"error": err.Error()})
		} else {
			logger.System(logx.Info, "moli serve 运行中", map[string]any{
				"url": cfg.Moli.URL, "maxTab": cfg.Moli.MaxTab,
				"memoryLimitMb": cfg.Moli.MemoryLimitMb, "cookieJar": cfg.Moli.CookieJar,
			})
			go moliServeMonitor(srv.MoliServe(), logger, 30*time.Second)
		}
	}

	// 自动备份（VACUUM INTO 一致性快照，自动包含 WAL 数据）。
	// BackupIntervalSec > 0 时启用；每隔该秒数备份一次到 data/backups/，保留最近 BackupKeep 份。
	// 始终启动后台 goroutine，运行时修改配置即时生效（intervalSec=0 时不执行备份，仅短暂轮询）。
	backupDir := filepath.Join(filepath.Dir(libDbPath), "backups")
	go func() {
		var intervalSec, keep int
		for {
			intervalSec, keep = cfg.MemoryBackup()
			if intervalSec > 0 {
				time.Sleep(time.Duration(intervalSec) * time.Second)
				ts := time.Now().Format("20060102-150405")
				out := filepath.Join(backupDir, fmt.Sprintf("mysearch-%s.db", ts))
				if err := backup.Backup(libDbPath, out, keep, true); err != nil {
					log.Printf("自动备份失败: %v", err)
				} else {
					log.Printf("自动备份完成: %s", out)
				}
			} else {
				time.Sleep(time.Second) // 未启用，短暂轮询配置
			}
		}
	}()
	if intervalSec, _ := cfg.MemoryBackup(); intervalSec > 0 {
		keep, _ := cfg.MemoryBackup()
		log.Printf("自动备份已启用: interval=%ds keep=%d dir=%s", intervalSec, keep, backupDir)
	}

	// 自动去重：按 content_hash 聚合，保留最早一条，删除其余重复行。
	// DedupIntervalSec > 0 时启用；每隔该秒数执行一次去重。
	dedupIntervalSec := cfg.MemoryDedup()
	if dedupIntervalSec > 0 {
		go func() {
			for {
				time.Sleep(time.Duration(dedupIntervalSec) * time.Second)
				n, err := gw.DedupLib()
				if err != nil {
					log.Printf("自动去重失败: %v", err)
				} else if n > 0 {
					log.Printf("自动去重完成: 删除了 %d 条重复行", n)
				}
			}
		}()
		log.Printf("自动去重已启用: interval=%ds", dedupIntervalSec)
	}

	addr := fmt.Sprintf("%s:%d", cfg.Bind, cfg.Port)
	log.Printf("mysearch listening on %s (lib=%s)", addr, libDbPath)
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

// moliServer moli serve 守护所需的最小能力（供 moliServeMonitor 使用）。
// 接口化便于测试注入 fake（不启动真实 moli serve）。
type moliServer interface {
	Healthy() bool
	Restart() error
	EnforceLimits() (string, error)
}

// moliServeMonitor 周期管理闭环：
//   - 健康检查：serve 进程死 / CDP 无响应 → 自动重启（拉起）；
//   - 施限：tab 超上限关最旧 tab / RSS 超内存上限重启。日志记录动作。
// 接收接口（moliServer）使测试可注入 fake，不依赖真实 ServeManager；
// interval 可注入（生产 30s，测试用毫秒）。
func moliServeMonitor(s moliServer, logger *logx.Logger, interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for range t.C {
		if !s.Healthy() {
			if err := s.Restart(); err != nil {
				logger.System(logx.Warn, "moli serve 不健康，自动重启失败", map[string]any{"error": err.Error()})
			} else {
				logger.System(logx.Info, "moli serve 不健康，已自动重启（健康检查闭环）", nil)
			}
			continue
		}
		if action, err := s.EnforceLimits(); err != nil {
			logger.System(logx.Warn, "moli serve 施限失败", map[string]any{"error": err.Error()})
		} else if action != "" {
			logger.System(logx.Info, "moli serve 施限", map[string]any{"action": action})
		}
	}
}
