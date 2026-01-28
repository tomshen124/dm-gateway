package dm

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
)

// TableInitializer 表初始化器
type TableInitializer struct {
	db *sql.DB
}

// NewTableInitializer 创建表初始化器
func NewTableInitializer(db *sql.DB) *TableInitializer {
	return &TableInitializer{
		db: db,
	}
}

// InitializeTables 初始化所有必要的表
func (ti *TableInitializer) InitializeTables() error {
	// 从环境变量检查是否启用自动建表
	if os.Getenv("DB_AUTO_CREATE_TABLES") == "false" {
		log.Println("自动建表已禁用 (DB_AUTO_CREATE_TABLES=false)")
		return nil
	}

	log.Println("检查并初始化数据库表...")

	// 定义需要创建的表
	tables := []struct {
		name   string
		create func() error
	}{
		{"gateway_operation_log", ti.createOperationLogTable},
		{"gateway_connection_pool", ti.createConnectionPoolTable},
		{"gateway_sql_statistics", ti.createSQLStatisticsTable},
		{"gateway_active_sessions", ti.createActiveSessionsTable},
	}

	// 依次检查并创建表
	for _, table := range tables {
		exists, err := ti.tableExists(table.name)
		if err != nil {
			log.Printf("检查表 %s 失败: %v", table.name, err)
			continue
		}

		if !exists {
			log.Printf("创建表: %s", table.name)
			if err := table.create(); err != nil {
				log.Printf("创建表 %s 失败: %v", table.name, err)
				// 继续创建其他表，不中断
			} else {
				log.Printf("✓ 表 %s 创建成功", table.name)
			}
		} else {
			log.Printf("→ 表 %s 已存在", table.name)
		}
	}

	return nil
}

// tableExists 检查表是否存在
func (ti *TableInitializer) tableExists(tableName string) (bool, error) {
	// DM数据库检查表是否存在的查询
	query := `
		SELECT COUNT(*) 
		FROM USER_TABLES 
		WHERE UPPER(TABLE_NAME) = UPPER(?)
	`

	var count int
	err := ti.db.QueryRow(query, tableName).Scan(&count)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// createOperationLogTable 创建操作日志表
func (ti *TableInitializer) createOperationLogTable() error {
	// 使用简化的表结构，确保兼容性
	createSQL := `
		CREATE TABLE gateway_operation_log (
			id BIGINT IDENTITY(1,1) PRIMARY KEY,
			session_id VARCHAR(64),
			connection_id VARCHAR(64),
			client_ip VARCHAR(45),
			client_port INT,
			user_name VARCHAR(100),
			db_name VARCHAR(100),
			schema_name VARCHAR(100),
			operation_type VARCHAR(50),
			operation_category VARCHAR(30),
			sql_text CLOB,
			sql_hash VARCHAR(64),
			status VARCHAR(20),
			error_code VARCHAR(20),
			error_msg CLOB,
			affected_rows BIGINT DEFAULT 0,
			returned_rows BIGINT DEFAULT 0,
			exec_time_ms BIGINT,
			parse_time_ms BIGINT,
			wait_time_ms BIGINT,
			cpu_usage DECIMAL(5,2),
			memory_usage BIGINT,
			io_read_bytes BIGINT,
			io_write_bytes BIGINT,
			request_time TIMESTAMP,
			response_time TIMESTAMP,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			request_id VARCHAR(64),
			trace_id VARCHAR(64),
			extra_info CLOB
		)
	`

	if _, err := ti.db.Exec(createSQL); err != nil {
		return fmt.Errorf("创建表失败: %w", err)
	}

	// 创建索引（忽略错误，因为索引可能已存在）
	indexes := []string{
		"CREATE INDEX idx_gol_session_id ON gateway_operation_log(session_id)",
		"CREATE INDEX idx_gol_request_time ON gateway_operation_log(request_time)",
		"CREATE INDEX idx_gol_operation_type ON gateway_operation_log(operation_type)",
		"CREATE INDEX idx_gol_status ON gateway_operation_log(status)",
		"CREATE INDEX idx_gol_exec_time ON gateway_operation_log(exec_time_ms)",
	}

	for _, idx := range indexes {
		ti.db.Exec(idx) // 忽略错误
	}

	return nil
}

// createConnectionPoolTable 创建连接池监控表
func (ti *TableInitializer) createConnectionPoolTable() error {
	createSQL := `
		CREATE TABLE gateway_connection_pool (
			id BIGINT IDENTITY(1,1) PRIMARY KEY,
			pool_name VARCHAR(100) NOT NULL,
			pool_type VARCHAR(50),
			host VARCHAR(255) NOT NULL,
			port INT NOT NULL,
			db_name VARCHAR(100),
			total_connections INT DEFAULT 0,
			active_connections INT DEFAULT 0,
			idle_connections INT DEFAULT 0,
			wait_count INT DEFAULT 0,
			min_connections INT,
			max_connections INT,
			max_idle_time INT,
			connection_timeout INT,
			total_acquired BIGINT DEFAULT 0,
			total_released BIGINT DEFAULT 0,
			total_created BIGINT DEFAULT 0,
			total_destroyed BIGINT DEFAULT 0,
			connection_errors INT DEFAULT 0,
			timeout_errors INT DEFAULT 0,
			status VARCHAR(20),
			last_check_time TIMESTAMP,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			CONSTRAINT uk_pool_name UNIQUE (pool_name)
		)
	`

	if _, err := ti.db.Exec(createSQL); err != nil {
		// 如果是约束冲突，尝试不带约束创建
		if strings.Contains(err.Error(), "uk_pool_name") {
			createSQL = strings.Replace(createSQL,
				", CONSTRAINT uk_pool_name UNIQUE (pool_name)", "", 1)
			_, err = ti.db.Exec(createSQL)
		}
		if err != nil {
			return fmt.Errorf("创建表失败: %w", err)
		}
	}

	// 创建索引
	ti.db.Exec("CREATE INDEX idx_gcp_host_port ON gateway_connection_pool(host, port)")
	ti.db.Exec("CREATE INDEX idx_gcp_status ON gateway_connection_pool(status)")

	return nil
}

// createSQLStatisticsTable 创建SQL统计表
func (ti *TableInitializer) createSQLStatisticsTable() error {
	createSQL := `
		CREATE TABLE gateway_sql_statistics (
			id BIGINT IDENTITY(1,1) PRIMARY KEY,
			sql_hash VARCHAR(64) NOT NULL,
			sql_template CLOB,
			exec_count BIGINT DEFAULT 0,
			total_exec_time_ms BIGINT DEFAULT 0,
			avg_exec_time_ms BIGINT DEFAULT 0,
			min_exec_time_ms BIGINT,
			max_exec_time_ms BIGINT,
			total_rows_affected BIGINT DEFAULT 0,
			total_rows_returned BIGINT DEFAULT 0,
			error_count INT DEFAULT 0,
			last_error_msg CLOB,
			last_error_time TIMESTAMP,
			first_seen TIMESTAMP,
			last_seen TIMESTAMP,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			CONSTRAINT uk_sql_hash UNIQUE (sql_hash)
		)
	`

	if _, err := ti.db.Exec(createSQL); err != nil {
		// 如果是约束冲突，尝试不带约束创建
		if strings.Contains(err.Error(), "uk_sql_hash") {
			createSQL = strings.Replace(createSQL,
				", CONSTRAINT uk_sql_hash UNIQUE (sql_hash)", "", 1)
			_, err = ti.db.Exec(createSQL)
		}
		if err != nil {
			return fmt.Errorf("创建表失败: %w", err)
		}
	}

	// 创建索引
	ti.db.Exec("CREATE INDEX idx_gss_exec_count ON gateway_sql_statistics(exec_count DESC)")
	ti.db.Exec("CREATE INDEX idx_gss_avg_exec_time ON gateway_sql_statistics(avg_exec_time_ms DESC)")

	return nil
}

// createActiveSessionsTable 创建活动会话表
func (ti *TableInitializer) createActiveSessionsTable() error {
	createSQL := `
		CREATE TABLE gateway_active_sessions (
			session_id VARCHAR(64) PRIMARY KEY,
			connection_id VARCHAR(64),
			client_ip VARCHAR(45),
			client_port INT,
			client_app VARCHAR(255),
			user_name VARCHAR(100),
			db_name VARCHAR(100),
			status VARCHAR(30),
			current_sql CLOB,
			current_sql_start_time TIMESTAMP,
			total_queries BIGINT DEFAULT 0,
			total_transactions BIGINT DEFAULT 0,
			total_exec_time_ms BIGINT DEFAULT 0,
			connect_time TIMESTAMP,
			last_active_time TIMESTAMP,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`

	if _, err := ti.db.Exec(createSQL); err != nil {
		return fmt.Errorf("创建表失败: %w", err)
	}

	// 创建索引
	ti.db.Exec("CREATE INDEX idx_gas_user ON gateway_active_sessions(user_name)")
	ti.db.Exec("CREATE INDEX idx_gas_status ON gateway_active_sessions(status)")
	ti.db.Exec("CREATE INDEX idx_gas_connect_time ON gateway_active_sessions(connect_time)")

	return nil
}

// AutoInitialize 自动初始化（从环境变量读取配置）
func AutoInitialize(db *sql.DB) error {
	// 默认启用，除非明确设置为 false
	if os.Getenv("DB_AUTO_CREATE_TABLES") == "false" {
		log.Println("自动建表功能已禁用 (DB_AUTO_CREATE_TABLES=false)")
		return nil
	}

	initializer := NewTableInitializer(db)
	return initializer.InitializeTables()
}

// CheckTablesHealth 检查表健康状态
func (ti *TableInitializer) CheckTablesHealth() (map[string]bool, error) {
	tables := []string{
		"gateway_operation_log",
		"gateway_connection_pool",
		"gateway_sql_statistics",
		"gateway_active_sessions",
	}

	result := make(map[string]bool)

	for _, table := range tables {
		exists, err := ti.tableExists(table)
		if err != nil {
			result[table] = false
		} else {
			result[table] = exists
		}
	}

	return result, nil
}

// GetTableStats 获取表统计信息
func (ti *TableInitializer) GetTableStats() (map[string]int64, error) {
	stats := make(map[string]int64)

	tables := []string{
		"gateway_operation_log",
		"gateway_connection_pool",
		"gateway_sql_statistics",
		"gateway_active_sessions",
	}

	for _, table := range tables {
		var count int64
		query := fmt.Sprintf("SELECT COUNT(*) FROM %s", table)
		err := ti.db.QueryRow(query).Scan(&count)
		if err != nil {
			// 表不存在或查询失败
			count = -1
		}
		stats[table] = count
	}

	return stats, nil
}
