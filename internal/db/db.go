package db

import (
	"context"
	"database/sql"
	"errors"
	"runtime"
	"time"

	dm "dm" // Dameng Go driver & helpers

	"dm-gateway/internal/config"
	"dm-gateway/internal/logging"
)

var sqlDB *sql.DB
var cfg config.Config

func Init(c config.Config) error {
	cfg = c
	dsn := cfg.BuildDSN()

	// TODO: Replace "dm" with actual driver name when DM driver is available
	db, err := sql.Open("dm", dsn)
	if err != nil {
		logging.Errorw("db_open_failed", "error", err)
		return err
	}

	maxOpen, maxIdle := cfg.MaxOpenConns, cfg.MaxIdleConns
	if cfg.AutoTunePool {
		autoOpen, autoIdle := autoPoolSizing()
		if maxOpen <= 0 {
			maxOpen = autoOpen
		}
		if maxIdle <= 0 {
			maxIdle = autoIdle
		}
		// keep idle <= open
		if maxIdle > maxOpen {
			maxIdle = maxOpen
		}
		logging.Infow("db_pool_autotune_applied",
			"cpu", runtime.NumCPU(),
			"max_open", maxOpen,
			"max_idle", maxIdle,
		)
	}
	// pool
	if maxOpen > 0 {
		db.SetMaxOpenConns(maxOpen)
	}
	if maxIdle > 0 {
		db.SetMaxIdleConns(maxIdle)
	}
	db.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetimeMs) * time.Millisecond)

	// allow starting without pinging DB in certain environments
	if cfg.AllowStartWithoutDB {
		sqlDB = db
		logging.Warnw("db_ping_skipped_allow_start_without_db")
		return nil
	}

	if err := db.Ping(); err != nil {
		_ = db.Close()
		logging.Errorw("db_ping_failed", "error", err)
		return err
	}
	sqlDB = db
	logging.Infow("db_connected")

	// Initialize prepared statement cache
	InitStmtCache(cfg.EnableStmtCache, cfg.StmtCacheSize)

	// Auto-initialize tables if enabled
	if err := dm.AutoInitialize(db); err != nil {
		logging.Warnw("auto_table_init_failed", "error", err)
	}

	return nil
}

func Close() error {
	// Clear statement cache before closing DB
	ClearStmtCache()

	if sqlDB != nil {
		return sqlDB.Close()
	}
	return nil
}

func WithTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	to := time.Duration(cfg.QueryTimeoutMs) * time.Millisecond
	return context.WithTimeout(ctx, to)
}

func Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if sqlDB == nil {
		return nil, errors.New("db not initialized")
	}
	start := time.Now()
	res, err := sqlDB.ExecContext(ctx, query, args...)
	dur := time.Since(start)
	if err != nil {
		logging.Errorw("db_exec_error", "duration_ms", dur.Milliseconds(), "error", err)
		return res, err
	}
	if int(dur.Milliseconds()) >= logging.SlowQueryThresholdMs() {
		logging.Warnw("db_exec_slow", "duration_ms", dur.Milliseconds())
	}
	return res, nil
}

func Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if sqlDB == nil {
		return nil, errors.New("db not initialized")
	}
	start := time.Now()
	rows, err := sqlDB.QueryContext(ctx, query, args...)
	dur := time.Since(start)
	if err != nil {
		logging.Errorw("db_query_error", "duration_ms", dur.Milliseconds(), "error", err)
		return nil, err
	}
	if int(dur.Milliseconds()) >= logging.SlowQueryThresholdMs() {
		logging.Warnw("db_query_slow", "duration_ms", dur.Milliseconds())
	}
	return rows, nil
}

func QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	if sqlDB == nil {
		// Return a row that will error when scanned
		return (&sql.DB{}).QueryRowContext(ctx, "")
	}
	return sqlDB.QueryRowContext(ctx, query, args...)
}

func BeginTx(ctx context.Context) (*sql.Tx, error) {
	if sqlDB == nil {
		return nil, errors.New("db not initialized")
	}
	return sqlDB.BeginTx(ctx, nil)
}

func Ping(ctx context.Context) error {
	if sqlDB == nil {
		return errors.New("db not initialized")
	}
	start := time.Now()
	err := sqlDB.PingContext(ctx)
	if err != nil {
		logging.Errorw("db_ping_error", "duration_ms", time.Since(start).Milliseconds(), "error", err)
		return err
	}
	return nil
}

// GetStats 返回数据库连接池统计信息
func GetStats() sql.DBStats {
	if sqlDB == nil {
		return sql.DBStats{}
	}
	return sqlDB.Stats()
}

// Instance returns the underlying *sql.DB for advanced integrations.
func Instance() *sql.DB {
	return sqlDB
}

// autoPoolSizing returns a conservative pool size based on CPU cores.
// Aim: coexist with主服务，不抢占所有资源，同时避免过小的池限制吞吐。
func autoPoolSizing() (open int, idle int) {
	cores := runtime.NumCPU()
	// open: 4x cores but capped to avoid overstress; floor at 8 to avoid too small pools
	open = cores * 4
	if open < 8 {
		open = 8
	}
	if open > 64 {
		open = 64
	}
	// idle: about 2x cores, never below 4, and not exceeding open
	idle = cores * 2
	if idle < 4 {
		idle = 4
	}
	if idle > open {
		idle = open
	}
	return
}
