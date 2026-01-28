package logging

import (
	"database/sql"
	"runtime"
	"sync/atomic"
	"time"
)

var (
	// 启动时间
	startTime = time.Now()
	
	// 请求计数
	totalRequests  uint64
	failedRequests uint64
	slowRequests   uint64
)

// IncrementRequests 增加请求计数
func IncrementRequests(failed bool, slow bool) {
	atomic.AddUint64(&totalRequests, 1)
	if failed {
		atomic.AddUint64(&failedRequests, 1)
	}
	if slow {
		atomic.AddUint64(&slowRequests, 1)
	}
}

// LogStats 定期输出统计信息到日志
func LogStats(dbStats func() sql.DBStats, stmtCacheStats func() map[string]interface{}) {
	ticker := time.NewTicker(5 * time.Minute) // 每5分钟输出一次
	go func() {
		for range ticker.C {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)

			stats := dbStats()
			cacheStats := stmtCacheStats()

			fields := []interface{}{
				"uptime_hours", time.Since(startTime).Hours(),
				"total_requests", atomic.LoadUint64(&totalRequests),
				"failed_requests", atomic.LoadUint64(&failedRequests),
				"slow_requests", atomic.LoadUint64(&slowRequests),
				"goroutines", runtime.NumGoroutine(),
				"memory_mb", m.Alloc / 1024 / 1024,
				"gc_count", m.NumGC,
				"db_open", stats.OpenConnections,
				"db_idle", stats.Idle,
				"db_in_use", stats.InUse,
				"db_wait_count", stats.WaitCount,
				"db_wait_duration_ms", stats.WaitDuration.Milliseconds(),
			}

			// Add stmt cache stats if enabled
			if enabled, ok := cacheStats["enabled"].(bool); ok && enabled {
				fields = append(fields,
					"stmt_cache_size", cacheStats["size"],
					"stmt_cache_hits", cacheStats["hits"],
					"stmt_cache_misses", cacheStats["misses"],
					"stmt_cache_hit_rate", cacheStats["hit_rate"],
				)
			}

			Infow("gateway_stats", fields...)

			// 如果连接池等待时间过长，输出警告
			if stats.WaitCount > 100 {
				Warnw("connection_pool_pressure",
					"wait_count", stats.WaitCount,
					"wait_duration_ms", stats.WaitDuration.Milliseconds(),
					"open_connections", stats.OpenConnections,
					"max_open", stats.MaxOpenConnections,
				)
			}
		}
	}()
}

// LogSystemInfo 启动时输出系统信息
func LogSystemInfo() {
	Infow("system_info",
		"go_version", runtime.Version(),
		"num_cpu", runtime.NumCPU(),
		"arch", runtime.GOARCH,
		"os", runtime.GOOS,
	)
}