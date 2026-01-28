-- DM数据库操作日志表创建脚本
-- 适配达梦数据库语法

-- 1. 操作日志主表
CREATE TABLE IF NOT EXISTS gateway_operation_log (
    id BIGINT IDENTITY(1,1) PRIMARY KEY,
    -- 会话信息
    session_id VARCHAR(64) NOT NULL,
    connection_id VARCHAR(64),
    client_ip VARCHAR(45),
    client_port INT,
    
    -- 用户和数据库信息  
    user_name VARCHAR(100),
    db_name VARCHAR(100),
    schema_name VARCHAR(100),
    
    -- 操作信息
    operation_type VARCHAR(50) NOT NULL,
    operation_category VARCHAR(30),
    sql_text CLOB,
    sql_hash VARCHAR(64),
    
    -- 执行结果
    status VARCHAR(20) NOT NULL,
    error_code VARCHAR(20),
    error_msg CLOB,
    
    -- 性能指标
    affected_rows BIGINT DEFAULT 0,
    returned_rows BIGINT DEFAULT 0,
    exec_time_ms BIGINT,
    parse_time_ms BIGINT,
    wait_time_ms BIGINT,
    
    -- 资源消耗
    cpu_usage DECIMAL(5,2),
    memory_usage BIGINT,
    io_read_bytes BIGINT,
    io_write_bytes BIGINT,
    
    -- 时间戳
    request_time TIMESTAMP(3) NOT NULL,
    response_time TIMESTAMP(3),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- 扩展信息
    request_id VARCHAR(64),
    trace_id VARCHAR(64),
    extra_info CLOB
);

-- 创建索引
CREATE INDEX idx_gol_session_id ON gateway_operation_log(session_id);
CREATE INDEX idx_gol_user_name ON gateway_operation_log(user_name);
CREATE INDEX idx_gol_operation_type ON gateway_operation_log(operation_type);
CREATE INDEX idx_gol_status ON gateway_operation_log(status);
CREATE INDEX idx_gol_request_time ON gateway_operation_log(request_time);
CREATE INDEX idx_gol_sql_hash ON gateway_operation_log(sql_hash);
CREATE INDEX idx_gol_exec_time ON gateway_operation_log(exec_time_ms);

COMMENT ON TABLE gateway_operation_log IS '网关操作日志表';
COMMENT ON COLUMN gateway_operation_log.session_id IS '会话ID';
COMMENT ON COLUMN gateway_operation_log.connection_id IS '连接ID';
COMMENT ON COLUMN gateway_operation_log.client_ip IS '客户端IP地址';
COMMENT ON COLUMN gateway_operation_log.operation_type IS '操作类型(CONNECT/SELECT/INSERT/UPDATE/DELETE等)';
COMMENT ON COLUMN gateway_operation_log.sql_text IS 'SQL语句文本';
COMMENT ON COLUMN gateway_operation_log.status IS '执行状态(SUCCESS/FAILED/TIMEOUT)';
COMMENT ON COLUMN gateway_operation_log.exec_time_ms IS '执行耗时(毫秒)';

-- 2. 连接池监控表
CREATE TABLE IF NOT EXISTS gateway_connection_pool (
    id BIGINT IDENTITY(1,1) PRIMARY KEY,
    pool_name VARCHAR(100) NOT NULL,
    pool_type VARCHAR(50),
    
    -- 目标数据库信息
    host VARCHAR(255) NOT NULL,
    port INT NOT NULL,
    db_name VARCHAR(100),
    
    -- 连接池指标
    total_connections INT DEFAULT 0,
    active_connections INT DEFAULT 0,
    idle_connections INT DEFAULT 0,
    wait_count INT DEFAULT 0,
    
    -- 配置信息
    min_connections INT,
    max_connections INT,
    max_idle_time INT,
    connection_timeout INT,
    
    -- 性能统计
    total_acquired BIGINT DEFAULT 0,
    total_released BIGINT DEFAULT 0,
    total_created BIGINT DEFAULT 0,
    total_destroyed BIGINT DEFAULT 0,
    
    -- 错误统计
    connection_errors INT DEFAULT 0,
    timeout_errors INT DEFAULT 0,
    
    -- 状态和时间
    status VARCHAR(20),
    last_check_time TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    CONSTRAINT uk_pool_name UNIQUE (pool_name)
);

CREATE INDEX idx_gcp_host_port ON gateway_connection_pool(host, port);
CREATE INDEX idx_gcp_status ON gateway_connection_pool(status);

COMMENT ON TABLE gateway_connection_pool IS '连接池监控表';

-- 3. SQL统计表
CREATE TABLE IF NOT EXISTS gateway_sql_statistics (
    id BIGINT IDENTITY(1,1) PRIMARY KEY,
    sql_hash VARCHAR(64) NOT NULL,
    sql_template CLOB,
    
    -- 执行统计
    exec_count BIGINT DEFAULT 0,
    total_exec_time_ms BIGINT DEFAULT 0,
    avg_exec_time_ms BIGINT DEFAULT 0,
    min_exec_time_ms BIGINT,
    max_exec_time_ms BIGINT,
    
    -- 数据统计
    total_rows_affected BIGINT DEFAULT 0,
    total_rows_returned BIGINT DEFAULT 0,
    
    -- 错误统计
    error_count INT DEFAULT 0,
    last_error_msg CLOB,
    last_error_time TIMESTAMP,
    
    -- 时间信息
    first_seen TIMESTAMP,
    last_seen TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    CONSTRAINT uk_sql_hash UNIQUE (sql_hash)
);

CREATE INDEX idx_gss_exec_count ON gateway_sql_statistics(exec_count DESC);
CREATE INDEX idx_gss_avg_exec_time ON gateway_sql_statistics(avg_exec_time_ms DESC);

COMMENT ON TABLE gateway_sql_statistics IS 'SQL统计分析表';

-- 4. 活动会话表
CREATE TABLE IF NOT EXISTS gateway_active_sessions (
    session_id VARCHAR(64) PRIMARY KEY,
    connection_id VARCHAR(64),
    
    -- 客户端信息
    client_ip VARCHAR(45),
    client_port INT,
    client_app VARCHAR(255),
    
    -- 用户信息
    user_name VARCHAR(100),
    db_name VARCHAR(100),
    
    -- 会话状态
    status VARCHAR(30),
    current_sql CLOB,
    current_sql_start_time TIMESTAMP(3),
    
    -- 统计信息
    total_queries BIGINT DEFAULT 0,
    total_transactions BIGINT DEFAULT 0,
    total_exec_time_ms BIGINT DEFAULT 0,
    
    -- 时间信息
    connect_time TIMESTAMP(3),
    last_active_time TIMESTAMP(3),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_gas_user ON gateway_active_sessions(user_name);
CREATE INDEX idx_gas_status ON gateway_active_sessions(status);
CREATE INDEX idx_gas_connect_time ON gateway_active_sessions(connect_time);

COMMENT ON TABLE gateway_active_sessions IS '活动会话表';

-- 5. 迁移版本记录表
CREATE TABLE IF NOT EXISTS gateway_schema_migrations (
    version VARCHAR(14) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    execution_time_ms BIGINT,
    success NUMBER(1) DEFAULT 1,
    error_msg CLOB
);

CREATE INDEX idx_migrations_applied ON gateway_schema_migrations(applied_at);

COMMENT ON TABLE gateway_schema_migrations IS '数据库迁移版本记录表';

-- 插入初始迁移记录
INSERT INTO gateway_schema_migrations (version, name, execution_time_ms, success) 
VALUES ('20240116120000', 'create_operation_log_tables', 0, 1);

-- 查询验证表是否创建成功
SELECT 
    TABLE_NAME,
    COMMENTS 
FROM 
    USER_TAB_COMMENTS 
WHERE 
    TABLE_NAME LIKE 'GATEWAY_%'
ORDER BY 
    TABLE_NAME;