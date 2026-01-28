package migrations

import (
	"database/sql"
	"dm"
)

// Migration001CreateOperationLogTables 创建操作日志相关表
type Migration001CreateOperationLogTables struct{}

func (m *Migration001CreateOperationLogTables) Version() string {
	return "20240116120000" // 2024-01-16 12:00:00
}

func (m *Migration001CreateOperationLogTables) Name() string {
	return "create_operation_log_tables"
}

func (m *Migration001CreateOperationLogTables) Up(tx *sql.Tx) error {
	// 1. 创建操作日志表
	if err := m.createOperationLogTable(tx); err != nil {
		return err
	}
	
	// 2. 创建连接池监控表
	if err := m.createConnectionPoolTable(tx); err != nil {
		return err
	}
	
	// 3. 创建SQL统计表
	if err := m.createSQLStatisticsTable(tx); err != nil {
		return err
	}
	
	// 4. 创建活动会话表
	if err := m.createActiveSessionsTable(tx); err != nil {
		return err
	}
	
	return nil
}

func (m *Migration001CreateOperationLogTables) Down(tx *sql.Tx) error {
	tables := []string{
		"gateway_active_sessions",
		"gateway_sql_statistics",
		"gateway_connection_pool",
		"gateway_operation_log",
	}
	
	for _, table := range tables {
		if _, err := tx.Exec("DROP TABLE IF EXISTS " + table); err != nil {
			return err
		}
	}
	
	return nil
}

func (m *Migration001CreateOperationLogTables) createOperationLogTable(tx *sql.Tx) error {
	query := `
		CREATE TABLE IF NOT EXISTS gateway_operation_log (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			session_id VARCHAR(64) NOT NULL COMMENT '会话ID',
			connection_id VARCHAR(64) COMMENT '连接ID',
			client_ip VARCHAR(45) COMMENT '客户端IP地址',
			client_port INT COMMENT '客户端端口',
			
			user_name VARCHAR(100) COMMENT '用户名',
			db_name VARCHAR(100) COMMENT '数据库名',
			schema_name VARCHAR(100) COMMENT 'Schema名称',
			
			operation_type VARCHAR(50) NOT NULL COMMENT '操作类型',
			operation_category VARCHAR(30) COMMENT '操作分类',
			sql_text TEXT COMMENT 'SQL语句文本',
			sql_hash VARCHAR(64) COMMENT 'SQL语句哈希值',
			
			status VARCHAR(20) NOT NULL COMMENT '执行状态',
			error_code VARCHAR(20) COMMENT '错误代码',
			error_msg TEXT COMMENT '错误信息',
			
			affected_rows BIGINT DEFAULT 0 COMMENT '影响行数',
			returned_rows BIGINT DEFAULT 0 COMMENT '返回行数',
			exec_time_ms BIGINT COMMENT '执行耗时(毫秒)',
			parse_time_ms BIGINT COMMENT '解析耗时(毫秒)',
			wait_time_ms BIGINT COMMENT '等待耗时(毫秒)',
			
			cpu_usage DECIMAL(5,2) COMMENT 'CPU使用率(%)',
			memory_usage BIGINT COMMENT '内存使用(字节)',
			io_read_bytes BIGINT COMMENT 'IO读取字节数',
			io_write_bytes BIGINT COMMENT 'IO写入字节数',
			
			request_time TIMESTAMP(3) NOT NULL COMMENT '请求时间',
			response_time TIMESTAMP(3) COMMENT '响应时间',
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP COMMENT '记录创建时间',
			
			request_id VARCHAR(64) COMMENT '请求ID',
			trace_id VARCHAR(64) COMMENT '分布式追踪ID',
			extra_info JSON COMMENT '额外信息',
			
			INDEX idx_session_id (session_id),
			INDEX idx_user_name (user_name),
			INDEX idx_operation_type (operation_type),
			INDEX idx_status (status),
			INDEX idx_request_time (request_time),
			INDEX idx_sql_hash (sql_hash),
			INDEX idx_exec_time (exec_time_ms)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='网关操作日志表'`
	
	_, err := tx.Exec(query)
	return err
}

func (m *Migration001CreateOperationLogTables) createConnectionPoolTable(tx *sql.Tx) error {
	query := `
		CREATE TABLE IF NOT EXISTS gateway_connection_pool (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			pool_name VARCHAR(100) NOT NULL COMMENT '连接池名称',
			pool_type VARCHAR(50) COMMENT '连接池类型',
			
			host VARCHAR(255) NOT NULL COMMENT '数据库主机',
			port INT NOT NULL COMMENT '端口',
			db_name VARCHAR(100) COMMENT '数据库名',
			
			total_connections INT DEFAULT 0 COMMENT '总连接数',
			active_connections INT DEFAULT 0 COMMENT '活动连接数',
			idle_connections INT DEFAULT 0 COMMENT '空闲连接数',
			wait_count INT DEFAULT 0 COMMENT '等待队列长度',
			
			min_connections INT COMMENT '最小连接数',
			max_connections INT COMMENT '最大连接数',
			max_idle_time INT COMMENT '最大空闲时间(秒)',
			connection_timeout INT COMMENT '连接超时时间(秒)',
			
			total_acquired BIGINT DEFAULT 0 COMMENT '总获取次数',
			total_released BIGINT DEFAULT 0 COMMENT '总释放次数',
			total_created BIGINT DEFAULT 0 COMMENT '总创建连接数',
			total_destroyed BIGINT DEFAULT 0 COMMENT '总销毁连接数',
			
			connection_errors INT DEFAULT 0 COMMENT '连接错误次数',
			timeout_errors INT DEFAULT 0 COMMENT '超时错误次数',
			
			status VARCHAR(20) COMMENT '状态',
			last_check_time TIMESTAMP COMMENT '最后检查时间',
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			
			UNIQUE KEY uk_pool_name (pool_name),
			INDEX idx_host_port (host, port),
			INDEX idx_status_pool (status)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='连接池监控表'`
	
	_, err := tx.Exec(query)
	return err
}

func (m *Migration001CreateOperationLogTables) createSQLStatisticsTable(tx *sql.Tx) error {
	query := `
		CREATE TABLE IF NOT EXISTS gateway_sql_statistics (
			id BIGINT PRIMARY KEY AUTO_INCREMENT,
			sql_hash VARCHAR(64) NOT NULL COMMENT 'SQL哈希值',
			sql_template TEXT COMMENT 'SQL模板',
			
			exec_count BIGINT DEFAULT 0 COMMENT '执行次数',
			total_exec_time_ms BIGINT DEFAULT 0 COMMENT '总执行时间',
			avg_exec_time_ms BIGINT DEFAULT 0 COMMENT '平均执行时间',
			min_exec_time_ms BIGINT COMMENT '最小执行时间',
			max_exec_time_ms BIGINT COMMENT '最大执行时间',
			
			total_rows_affected BIGINT DEFAULT 0 COMMENT '总影响行数',
			total_rows_returned BIGINT DEFAULT 0 COMMENT '总返回行数',
			
			error_count INT DEFAULT 0 COMMENT '错误次数',
			last_error_msg TEXT COMMENT '最后错误信息',
			last_error_time TIMESTAMP COMMENT '最后错误时间',
			
			first_seen TIMESTAMP COMMENT '首次出现时间',
			last_seen TIMESTAMP COMMENT '最后出现时间',
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			
			UNIQUE KEY uk_sql_hash (sql_hash),
			INDEX idx_exec_count (exec_count DESC),
			INDEX idx_avg_exec_time (avg_exec_time_ms DESC)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='SQL统计分析表'`
	
	_, err := tx.Exec(query)
	return err
}

func (m *Migration001CreateOperationLogTables) createActiveSessionsTable(tx *sql.Tx) error {
	query := `
		CREATE TABLE IF NOT EXISTS gateway_active_sessions (
			session_id VARCHAR(64) PRIMARY KEY COMMENT '会话ID',
			connection_id VARCHAR(64) COMMENT '连接ID',
			
			client_ip VARCHAR(45) COMMENT '客户端IP',
			client_port INT COMMENT '客户端端口',
			client_app VARCHAR(255) COMMENT '客户端应用',
			
			user_name VARCHAR(100) COMMENT '用户名',
			db_name VARCHAR(100) COMMENT '数据库名',
			
			status VARCHAR(30) COMMENT '状态',
			current_sql TEXT COMMENT '当前执行的SQL',
			current_sql_start_time TIMESTAMP(3) COMMENT '当前SQL开始时间',
			
			total_queries BIGINT DEFAULT 0 COMMENT '总查询数',
			total_transactions BIGINT DEFAULT 0 COMMENT '总事务数',
			total_exec_time_ms BIGINT DEFAULT 0 COMMENT '总执行时间',
			
			connect_time TIMESTAMP(3) COMMENT '连接时间',
			last_active_time TIMESTAMP(3) COMMENT '最后活动时间',
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			
			INDEX idx_user_sessions (user_name),
			INDEX idx_status_sessions (status),
			INDEX idx_connect_time (connect_time)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='活动会话表'`
	
	_, err := tx.Exec(query)
	return err
}

// RegisterMigrations 注册所有迁移
func RegisterMigrations(migrator *dm.Migrator) {
	// 注册第一个迁移
	migrator.Register(&Migration001CreateOperationLogTables{})

	// 后续迁移在这里注册
	// migrator.Register(&Migration002AddIndexes{})
	// migrator.Register(&Migration003AddPartitions{})
}
