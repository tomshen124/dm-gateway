package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"dm"
	"dm-gateway/migrations"
)

// InitDatabase 初始化数据库连接和迁移
func InitDatabase(config *DatabaseConfig) (*sql.DB, error) {
	// 构建连接字符串
	dsn := fmt.Sprintf("dm://%s:%s@%s:%d",
		config.User,
		config.Password,
		config.Host,
		config.Port,
	)
	if config.Database != "" {
		dsn = fmt.Sprintf("%s/%s", dsn, config.Database)
	}
	dsn += "?autoCommit=true"

	// 打开数据库连接
	db, err := sql.Open("dm", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库连接失败: %w", err)
	}

	// 测试连接
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	// 设置连接池参数
	db.SetMaxOpenConns(config.MaxOpenConns)
	db.SetMaxIdleConns(config.MaxIdleConns)
	db.SetConnMaxLifetime(config.ConnMaxLifetime)

	// 执行数据库迁移
	if config.AutoMigrate {
		if err := runMigrations(db); err != nil {
			return nil, fmt.Errorf("执行数据库迁移失败: %w", err)
		}
	}

	return db, nil
}

// runMigrations 执行数据库迁移
func runMigrations(db *sql.DB) error {
	// 创建迁移器
	migrator := dm.NewMigrator(db)

	// 注册所有迁移
	migrations.RegisterMigrations(migrator)

	// 执行自动迁移
	return migrator.AutoMigrate()
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Host            string
	Port            int
	User            string
	Password        string
	Database        string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	AutoMigrate     bool // 是否自动执行迁移
}

// DefaultDatabaseConfig 默认数据库配置
func DefaultDatabaseConfig() *DatabaseConfig {
	return &DatabaseConfig{
		Host:            "127.0.0.1",
		Port:            5236,
		User:            "SYSDBA",
		Password:        "SYSDBA",
		Database:        "DAMENG",
		MaxOpenConns:    25,
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
		AutoMigrate:     true,
	}
}

// 在应用启动时使用
func main() {
	// 从环境变量或配置文件加载配置
	config := LoadDatabaseConfig()

	// 初始化数据库（会自动执行迁移）
	db, err := InitDatabase(config)
	if err != nil {
		log.Fatalf("初始化数据库失败: %v", err)
	}
	defer db.Close()

	// 初始化操作日志记录器
	loggerConfig := &dm.LoggerConfig{
		BatchSize:     100,
		FlushInterval: 5 * time.Second,
		WorkerCount:   2,
		ChanSize:      10000,
	}

	logger := dm.NewOperationLogger(db, loggerConfig)
	dm.SetOperationLogger(logger)

	// 启动连接池监控
	monitor := dm.NewConnectionPoolMonitor(logger, "main_pool", config.Host, config.Port, config.Database)
	monitor.Start(30 * time.Second)
	defer monitor.Stop()

	// 启动应用...
	log.Println("网关服务启动成功，数据库迁移已完成")

	// 你的应用逻辑...
}

// LoadDatabaseConfig 从环境变量加载数据库配置
func LoadDatabaseConfig() *DatabaseConfig {
	config := DefaultDatabaseConfig()

	if host := os.Getenv("DB_HOST"); host != "" {
		config.Host = host
	}

	if port := os.Getenv("DB_PORT"); port != "" {
		if p, err := strconv.Atoi(port); err == nil {
			config.Port = p
		}
	}

	if user := os.Getenv("DB_USER"); user != "" {
		config.User = user
	}

	if pass := os.Getenv("DB_PASSWORD"); pass != "" {
		config.Password = pass
	}

	if name := os.Getenv("DB_NAME"); name != "" {
		config.Database = name
	}

	// 是否自动迁移
	if autoMigrate := os.Getenv("DB_AUTO_MIGRATE"); autoMigrate != "" {
		config.AutoMigrate = autoMigrate == "true"
	}

	return config
}
