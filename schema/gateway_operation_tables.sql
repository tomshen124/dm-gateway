-- 网关操作日志记录表设计
-- 用于记录所有通过网关的数据库操作

-- 1. 操作日志主表 - 记录每次操作的详细信息
CREATE TABLE IF NOT EXISTS gateway_operation_log (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    -- 会话信息
    session_id VARCHAR(64) NOT NULL COMMENT '会话ID',
    connection_id VARCHAR(64) COMMENT '连接ID',
    client_ip VARCHAR(45) COMMENT '客户端IP地址',
    client_port INT COMMENT '客户端端口',
    
    -- 用户和数据库信息
    user_name VARCHAR(100) COMMENT '用户名',
    db_name VARCHAR(100) COMMENT '数据库名',
    schema_name VARCHAR(100) COMMENT 'Schema名称',
    
    -- 操作信息
    operation_type VARCHAR(50) NOT NULL COMMENT '操作类型(CONNECT/DISCONNECT/SELECT/INSERT/UPDATE/DELETE/DDL/TRANSACTION)',
    operation_category VARCHAR(30) COMMENT '操作分类(DQL/DML/DDL/DCL/TCL)',
    sql_text TEXT COMMENT 'SQL语句文本',
    sql_hash VARCHAR(64) COMMENT 'SQL语句哈希值，用于统计',
    
    -- 执行结果
    status VARCHAR(20) NOT NULL COMMENT '执行状态(SUCCESS/FAILED/TIMEOUT/CANCELLED)',
    error_code VARCHAR(20) COMMENT '错误代码',
    error_msg TEXT COMMENT '错误信息',
    
    -- 性能指标
    affected_rows BIGINT DEFAULT 0 COMMENT '影响行数',
    returned_rows BIGINT DEFAULT 0 COMMENT '返回行数',
    exec_time_ms BIGINT COMMENT '执行耗时(毫秒)',
    parse_time_ms BIGINT COMMENT '解析耗时(毫秒)',
    wait_time_ms BIGINT COMMENT '等待耗时(毫秒)',
    
    -- 资源消耗
    cpu_usage DECIMAL(5,2) COMMENT 'CPU使用率(%)',
    memory_usage BIGINT COMMENT '内存使用(字节)',
    io_read_bytes BIGINT COMMENT 'IO读取字节数',
    io_write_bytes BIGINT COMMENT 'IO写入字节数',
    
    -- 时间戳
    request_time TIMESTAMP(3) NOT NULL COMMENT '请求时间',
    response_time TIMESTAMP(3) COMMENT '响应时间',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP COMMENT '记录创建时间',
    
    -- 扩展信息
    request_id VARCHAR(64) COMMENT '请求ID，用于链路追踪',
    trace_id VARCHAR(64) COMMENT '分布式追踪ID',
    extra_info JSON COMMENT '额外信息(JSON格式)'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='网关操作日志表';

-- 添加索引以提高查询性能
CREATE INDEX idx_session_id ON gateway_operation_log(session_id);
CREATE INDEX idx_user_name ON gateway_operation_log(user_name);
CREATE INDEX idx_operation_type ON gateway_operation_log(operation_type);
CREATE INDEX idx_status ON gateway_operation_log(status);
CREATE INDEX idx_request_time ON gateway_operation_log(request_time);
CREATE INDEX idx_sql_hash ON gateway_operation_log(sql_hash);
CREATE INDEX idx_exec_time ON gateway_operation_log(exec_time_ms);

-- 2. 连接池监控表 - 实时记录连接池状态
CREATE TABLE IF NOT EXISTS gateway_connection_pool (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    -- 连接池标识
    pool_name VARCHAR(100) NOT NULL COMMENT '连接池名称',
    pool_type VARCHAR(50) COMMENT '连接池类型',
    
    -- 目标数据库信息
    host VARCHAR(255) NOT NULL COMMENT '数据库主机',
    port INT NOT NULL COMMENT '端口',
    db_name VARCHAR(100) COMMENT '数据库名',
    
    -- 连接池指标
    total_connections INT DEFAULT 0 COMMENT '总连接数',
    active_connections INT DEFAULT 0 COMMENT '活动连接数',
    idle_connections INT DEFAULT 0 COMMENT '空闲连接数',
    wait_count INT DEFAULT 0 COMMENT '等待队列长度',
    
    -- 配置信息
    min_connections INT COMMENT '最小连接数',
    max_connections INT COMMENT '最大连接数',
    max_idle_time INT COMMENT '最大空闲时间(秒)',
    connection_timeout INT COMMENT '连接超时时间(秒)',
    
    -- 性能统计
    total_acquired BIGINT DEFAULT 0 COMMENT '总获取次数',
    total_released BIGINT DEFAULT 0 COMMENT '总释放次数',
    total_created BIGINT DEFAULT 0 COMMENT '总创建连接数',
    total_destroyed BIGINT DEFAULT 0 COMMENT '总销毁连接数',
    
    -- 错误统计
    connection_errors INT DEFAULT 0 COMMENT '连接错误次数',
    timeout_errors INT DEFAULT 0 COMMENT '超时错误次数',
    
    -- 状态和时间
    status VARCHAR(20) COMMENT '状态(ACTIVE/INACTIVE/ERROR)',
    last_check_time TIMESTAMP COMMENT '最后检查时间',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='连接池监控表';

-- 添加索引
CREATE INDEX idx_pool_name ON gateway_connection_pool(pool_name);
CREATE INDEX idx_host_port ON gateway_connection_pool(host, port);
CREATE INDEX idx_status_pool ON gateway_connection_pool(status);

-- 3. SQL统计表 - 用于SQL性能分析
CREATE TABLE IF NOT EXISTS gateway_sql_statistics (
    id BIGINT PRIMARY KEY AUTO_INCREMENT,
    sql_hash VARCHAR(64) NOT NULL COMMENT 'SQL哈希值',
    sql_template TEXT COMMENT 'SQL模板(参数化后)',
    
    -- 执行统计
    exec_count BIGINT DEFAULT 0 COMMENT '执行次数',
    total_exec_time_ms BIGINT DEFAULT 0 COMMENT '总执行时间(毫秒)',
    avg_exec_time_ms BIGINT DEFAULT 0 COMMENT '平均执行时间(毫秒)',
    min_exec_time_ms BIGINT COMMENT '最小执行时间(毫秒)',
    max_exec_time_ms BIGINT COMMENT '最大执行时间(毫秒)',
    
    -- 数据统计
    total_rows_affected BIGINT DEFAULT 0 COMMENT '总影响行数',
    total_rows_returned BIGINT DEFAULT 0 COMMENT '总返回行数',
    
    -- 错误统计
    error_count INT DEFAULT 0 COMMENT '错误次数',
    last_error_msg TEXT COMMENT '最后错误信息',
    last_error_time TIMESTAMP COMMENT '最后错误时间',
    
    -- 时间信息
    first_seen TIMESTAMP COMMENT '首次出现时间',
    last_seen TIMESTAMP COMMENT '最后出现时间',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    UNIQUE KEY uk_sql_hash (sql_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='SQL统计分析表';

-- 添加索引
CREATE INDEX idx_exec_count ON gateway_sql_statistics(exec_count DESC);
CREATE INDEX idx_avg_exec_time ON gateway_sql_statistics(avg_exec_time_ms DESC);

-- 4. 连接会话表 - 记录当前活动会话
CREATE TABLE IF NOT EXISTS gateway_active_sessions (
    session_id VARCHAR(64) PRIMARY KEY COMMENT '会话ID',
    connection_id VARCHAR(64) COMMENT '连接ID',
    
    -- 客户端信息
    client_ip VARCHAR(45) COMMENT '客户端IP',
    client_port INT COMMENT '客户端端口',
    client_app VARCHAR(255) COMMENT '客户端应用',
    
    -- 用户信息
    user_name VARCHAR(100) COMMENT '用户名',
    db_name VARCHAR(100) COMMENT '数据库名',
    
    -- 会话状态
    status VARCHAR(30) COMMENT '状态(ACTIVE/IDLE/BLOCKED/EXECUTING)',
    current_sql TEXT COMMENT '当前执行的SQL',
    current_sql_start_time TIMESTAMP(3) COMMENT '当前SQL开始时间',
    
    -- 统计信息
    total_queries BIGINT DEFAULT 0 COMMENT '总查询数',
    total_transactions BIGINT DEFAULT 0 COMMENT '总事务数',
    total_exec_time_ms BIGINT DEFAULT 0 COMMENT '总执行时间',
    
    -- 时间信息
    connect_time TIMESTAMP(3) COMMENT '连接时间',
    last_active_time TIMESTAMP(3) COMMENT '最后活动时间',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='活动会话表';

-- 添加索引
CREATE INDEX idx_user_sessions ON gateway_active_sessions(user_name);
CREATE INDEX idx_status_sessions ON gateway_active_sessions(status);
CREATE INDEX idx_connect_time ON gateway_active_sessions(connect_time);

-- 5. 创建分区表(可选，用于大数据量场景)
-- 按月分区操作日志表
ALTER TABLE gateway_operation_log 
PARTITION BY RANGE (TO_DAYS(request_time)) (
    PARTITION p202401 VALUES LESS THAN (TO_DAYS('2024-02-01')),
    PARTITION p202402 VALUES LESS THAN (TO_DAYS('2024-03-01')),
    PARTITION p202403 VALUES LESS THAN (TO_DAYS('2024-04-01')),
    PARTITION p202404 VALUES LESS THAN (TO_DAYS('2024-05-01')),
    PARTITION p202405 VALUES LESS THAN (TO_DAYS('2024-06-01')),
    PARTITION p202406 VALUES LESS THAN (TO_DAYS('2024-07-01')),
    PARTITION p_future VALUES LESS THAN MAXVALUE
);

-- 6. 创建数据清理存储过程
DELIMITER $$

CREATE PROCEDURE cleanup_old_logs(IN days_to_keep INT)
BEGIN
    -- 清理操作日志
    DELETE FROM gateway_operation_log 
    WHERE created_at < DATE_SUB(NOW(), INTERVAL days_to_keep DAY);
    
    -- 清理SQL统计中的过期数据
    DELETE FROM gateway_sql_statistics 
    WHERE last_seen < DATE_SUB(NOW(), INTERVAL days_to_keep * 2 DAY);
    
    -- 清理非活动会话
    DELETE FROM gateway_active_sessions 
    WHERE last_active_time < DATE_SUB(NOW(), INTERVAL 1 DAY);
END$$

DELIMITER ;

-- 7. 创建定时清理事件(每天凌晨2点执行)
CREATE EVENT IF NOT EXISTS clean_old_logs
ON SCHEDULE EVERY 1 DAY
STARTS CONCAT(CURRENT_DATE + INTERVAL 1 DAY, ' 02:00:00')
DO
    CALL cleanup_old_logs(30); -- 保留30天的日志