package dm

import (
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// OperationLog 操作日志结构体
type OperationLog struct {
	ID           int64  `db:"id"`
	SessionID    string `db:"session_id"`
	ConnectionID string `db:"connection_id"`
	ClientIP     string `db:"client_ip"`
	ClientPort   int    `db:"client_port"`

	// 用户和数据库信息
	UserName   string `db:"user_name"`
	DbName     string `db:"db_name"`
	SchemaName string `db:"schema_name"`

	// 操作信息
	OperationType     string `db:"operation_type"`
	OperationCategory string `db:"operation_category"`
	SQLText           string `db:"sql_text"`
	SQLHash           string `db:"sql_hash"`

	// 执行结果
	Status    string `db:"status"`
	ErrorCode string `db:"error_code"`
	ErrorMsg  string `db:"error_msg"`

	// 性能指标
	AffectedRows int64 `db:"affected_rows"`
	ReturnedRows int64 `db:"returned_rows"`
	ExecTimeMs   int64 `db:"exec_time_ms"`
	ParseTimeMs  int64 `db:"parse_time_ms"`
	WaitTimeMs   int64 `db:"wait_time_ms"`

	// 资源消耗
	CPUUsage     float64 `db:"cpu_usage"`
	MemoryUsage  int64   `db:"memory_usage"`
	IOReadBytes  int64   `db:"io_read_bytes"`
	IOWriteBytes int64   `db:"io_write_bytes"`

	// 时间戳
	RequestTime  time.Time `db:"request_time"`
	ResponseTime time.Time `db:"response_time"`
	CreatedAt    time.Time `db:"created_at"`

	// 扩展信息
	RequestID string                 `db:"request_id"`
	TraceID   string                 `db:"trace_id"`
	ExtraInfo map[string]interface{} `db:"extra_info"`
}

// ConnectionPoolStatus 连接池状态
type ConnectionPoolStatus struct {
	ID       int64  `db:"id"`
	PoolName string `db:"pool_name"`
	PoolType string `db:"pool_type"`

	// 目标数据库
	Host   string `db:"host"`
	Port   int    `db:"port"`
	DbName string `db:"db_name"`

	// 连接池指标
	TotalConnections  int `db:"total_connections"`
	ActiveConnections int `db:"active_connections"`
	IdleConnections   int `db:"idle_connections"`
	WaitCount         int `db:"wait_count"`

	// 配置
	MinConnections    int `db:"min_connections"`
	MaxConnections    int `db:"max_connections"`
	MaxIdleTime       int `db:"max_idle_time"`
	ConnectionTimeout int `db:"connection_timeout"`

	// 统计
	TotalAcquired  int64 `db:"total_acquired"`
	TotalReleased  int64 `db:"total_released"`
	TotalCreated   int64 `db:"total_created"`
	TotalDestroyed int64 `db:"total_destroyed"`

	// 错误统计
	ConnectionErrors int `db:"connection_errors"`
	TimeoutErrors    int `db:"timeout_errors"`

	// 状态和时间
	Status        string    `db:"status"`
	LastCheckTime time.Time `db:"last_check_time"`
	CreatedAt     time.Time `db:"created_at"`
	UpdatedAt     time.Time `db:"updated_at"`
}

// SQLStatistics SQL统计信息
type SQLStatistics struct {
	ID          int64  `db:"id"`
	SQLHash     string `db:"sql_hash"`
	SQLTemplate string `db:"sql_template"`

	// 执行统计
	ExecCount     int64 `db:"exec_count"`
	TotalExecTime int64 `db:"total_exec_time_ms"`
	AvgExecTime   int64 `db:"avg_exec_time_ms"`
	MinExecTime   int64 `db:"min_exec_time_ms"`
	MaxExecTime   int64 `db:"max_exec_time_ms"`

	// 数据统计
	TotalRowsAffected int64 `db:"total_rows_affected"`
	TotalRowsReturned int64 `db:"total_rows_returned"`

	// 错误统计
	ErrorCount    int       `db:"error_count"`
	LastErrorMsg  string    `db:"last_error_msg"`
	LastErrorTime time.Time `db:"last_error_time"`

	// 时间信息
	FirstSeen time.Time `db:"first_seen"`
	LastSeen  time.Time `db:"last_seen"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

// ActiveSession 活动会话
type ActiveSession struct {
	SessionID    string `db:"session_id"`
	ConnectionID string `db:"connection_id"`

	// 客户端信息
	ClientIP   string `db:"client_ip"`
	ClientPort int    `db:"client_port"`
	ClientApp  string `db:"client_app"`

	// 用户信息
	UserName string `db:"user_name"`
	DbName   string `db:"db_name"`

	// 会话状态
	Status              string    `db:"status"`
	CurrentSQL          string    `db:"current_sql"`
	CurrentSQLStartTime time.Time `db:"current_sql_start_time"`

	// 统计信息
	TotalQueries      int64 `db:"total_queries"`
	TotalTransactions int64 `db:"total_transactions"`
	TotalExecTimeMs   int64 `db:"total_exec_time_ms"`

	// 时间信息
	ConnectTime    time.Time `db:"connect_time"`
	LastActiveTime time.Time `db:"last_active_time"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

// OperationLogger 操作日志记录器接口
type OperationLogger interface {
	// 记录操作日志
	LogOperation(log *OperationLog) error

	// 批量记录操作日志
	LogOperationBatch(logs []*OperationLog) error

	// 更新连接池状态
	UpdateConnectionPoolStatus(status *ConnectionPoolStatus) error

	// 更新SQL统计
	UpdateSQLStatistics(sqlHash string, execTime int64, rowsAffected int64, isError bool) error

	// 管理活动会话
	AddActiveSession(session *ActiveSession) error
	UpdateActiveSession(sessionID string, status string, currentSQL string) error
	RemoveActiveSession(sessionID string) error

	// 查询接口
	GetOperationLogs(filter OperationLogFilter) ([]*OperationLog, error)
	GetSQLStatistics(topN int) ([]*SQLStatistics, error)
	GetActiveSessions() ([]*ActiveSession, error)
	GetConnectionPoolStatus(poolName string) (*ConnectionPoolStatus, error)
}

// OperationLogFilter 操作日志查询过滤器
type OperationLogFilter struct {
	SessionID     string
	UserName      string
	OperationType string
	Status        string
	StartTime     time.Time
	EndTime       time.Time
	MinExecTime   int64
	MaxExecTime   int64
	Limit         int
	Offset        int
}

// operationLoggerImpl 操作日志记录器实现
type operationLoggerImpl struct {
	db              *sql.DB
	logChan         chan *OperationLog
	batchSize       int
	flushInterval   time.Duration
	workerCount     int
	stopChan        chan struct{}
	wg              sync.WaitGroup
	sqlStatsCache   map[string]*SQLStatistics
	sqlStatsMutex   sync.RWMutex
	sessionCache    map[string]*ActiveSession
	sessionMutex    sync.RWMutex
	enableSQLStats  bool
	useLegacySchema bool
}

// NewOperationLogger 创建操作日志记录器
func NewOperationLogger(db *sql.DB, config *LoggerConfig) OperationLogger {
	if config == nil {
		config = &LoggerConfig{
			BatchSize:     100,
			FlushInterval: 5 * time.Second,
			WorkerCount:   2,
			ChanSize:      10000,
		}
	}

	logger := &operationLoggerImpl{
		db:             db,
		logChan:        make(chan *OperationLog, config.ChanSize),
		batchSize:      config.BatchSize,
		flushInterval:  config.FlushInterval,
		workerCount:    config.WorkerCount,
		stopChan:       make(chan struct{}),
		sqlStatsCache:  make(map[string]*SQLStatistics),
		sessionCache:   make(map[string]*ActiveSession),
		enableSQLStats: config.EnableSQLStats,
	}

	// 启动异步写入工作线程
	logger.start()

	return logger
}

// LoggerConfig 日志记录器配置
type LoggerConfig struct {
	BatchSize      int           // 批量写入大小
	FlushInterval  time.Duration // 刷新间隔
	WorkerCount    int           // 工作线程数
	ChanSize       int           // 通道缓冲大小
	EnableSQLStats bool          // 是否更新 SQL 统计
}

// start 启动异步写入工作线程
func (l *operationLoggerImpl) start() {
	for i := 0; i < l.workerCount; i++ {
		l.wg.Add(1)
		go l.worker()
	}

	// 启动SQL统计更新线程
	if l.enableSQLStats {
		l.wg.Add(1)
		go l.sqlStatsWorker()
	}

	// 启动会话清理线程
	l.wg.Add(1)
	go l.sessionCleanupWorker()
}

// worker 异步写入工作线程
func (l *operationLoggerImpl) worker() {
	defer l.wg.Done()

	batch := make([]*OperationLog, 0, l.batchSize)
	ticker := time.NewTicker(l.flushInterval)
	defer ticker.Stop()

	for {
		select {
		case log := <-l.logChan:
			batch = append(batch, log)
			if len(batch) >= l.batchSize {
				l.flushBatch(batch)
				batch = batch[:0]
			}

		case <-ticker.C:
			if len(batch) > 0 {
				l.flushBatch(batch)
				batch = batch[:0]
			}

		case <-l.stopChan:
			// 处理剩余的日志
			if len(batch) > 0 {
				l.flushBatch(batch)
			}
			return
		}
	}
}

// flushBatch 批量写入日志
func (l *operationLoggerImpl) flushBatch(batch []*OperationLog) {
	if len(batch) == 0 {
		return
	}

	if l.useLegacySchema {
		if err := l.flushWithSQL(batch, insertOperationLogLegacy, true); err != nil {
			fmt.Printf("Failed to flush legacy operation log batch: %v\n", err)
		}
		return
	}

	if err := l.flushWithSQL(batch, insertOperationLogFull, false); err != nil {
		if isMissingColumnError(err) {
			l.useLegacySchema = true
			fmt.Println("Detected legacy gateway_operation_log schema, falling back to compatibility mode")
			if err2 := l.flushWithSQL(batch, insertOperationLogLegacy, true); err2 != nil {
				fmt.Printf("Failed to flush operation log batch in legacy mode: %v\n", err2)
			}
		} else {
			fmt.Printf("Failed to flush operation log batch: %v\n", err)
		}
	}
}

var (
	insertOperationLogFull = `
		INSERT INTO gateway_operation_log (
			session_id, connection_id, client_ip, client_port,
			user_name, db_name, schema_name,
			operation_type, operation_category, sql_text, sql_hash,
			status, error_code, error_msg,
			affected_rows, returned_rows, exec_time_ms, parse_time_ms, wait_time_ms,
			cpu_usage, memory_usage, io_read_bytes, io_write_bytes,
			request_time, response_time,
			request_id, trace_id, extra_info
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	insertOperationLogLegacy = `
		INSERT INTO gateway_operation_log (
			session_id, connection_id, client_ip, client_port,
			user_name, db_name, schema_name,
			operation_type, operation_category, sql_text, sql_hash,
			status, error_code, error_msg,
			affected_rows, returned_rows, exec_time_ms, wait_time_ms,
			request_time, response_time,
			request_id, trace_id, extra_info
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
)

func (l *operationLoggerImpl) flushWithSQL(batch []*OperationLog, insertSQL string, legacy bool) error {
	tx, err := l.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // nolint: errcheck

	stmt, err := tx.Prepare(insertSQL)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, log := range batch {
		extraInfoJSON, _ := json.Marshal(log.ExtraInfo)
		var errExec error
		if legacy {
			_, errExec = stmt.Exec(
				log.SessionID, log.ConnectionID, log.ClientIP, log.ClientPort,
				log.UserName, log.DbName, log.SchemaName,
				log.OperationType, log.OperationCategory, log.SQLText, log.SQLHash,
				log.Status, log.ErrorCode, log.ErrorMsg,
				log.AffectedRows, log.ReturnedRows, log.ExecTimeMs, log.WaitTimeMs,
				log.RequestTime, log.ResponseTime,
				log.RequestID, log.TraceID, string(extraInfoJSON),
			)
		} else {
			_, errExec = stmt.Exec(
				log.SessionID, log.ConnectionID, log.ClientIP, log.ClientPort,
				log.UserName, log.DbName, log.SchemaName,
				log.OperationType, log.OperationCategory, log.SQLText, log.SQLHash,
				log.Status, log.ErrorCode, log.ErrorMsg,
				log.AffectedRows, log.ReturnedRows, log.ExecTimeMs, log.ParseTimeMs, log.WaitTimeMs,
				log.CPUUsage, log.MemoryUsage, log.IOReadBytes, log.IOWriteBytes,
				log.RequestTime, log.ResponseTime,
				log.RequestID, log.TraceID, string(extraInfoJSON),
			)
		}
		if errExec != nil {
			return errExec
		}
	}

	return tx.Commit()
}

func isMissingColumnError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "无效的列名") || strings.Contains(msg, "invalid column")
}

// LogOperation 记录单个操作日志
func (l *operationLoggerImpl) LogOperation(log *OperationLog) error {
	// 计算SQL哈希值
	if log.SQLText != "" && log.SQLHash == "" {
		log.SQLHash = calculateSQLHash(log.SQLText)
	}

	// 设置操作分类
	if log.OperationCategory == "" {
		log.OperationCategory = getOperationCategory(log.OperationType)
	}

	// 异步写入
	select {
	case l.logChan <- log:
		// 同时更新SQL统计
		if l.enableSQLStats && log.SQLHash != "" {
			l.UpdateSQLStatistics(log.SQLHash, log.ExecTimeMs, log.AffectedRows, log.Status != "SUCCESS")
		}
		return nil
	default:
		return fmt.Errorf("log channel is full")
	}
}

// LogOperationBatch 批量记录操作日志
func (l *operationLoggerImpl) LogOperationBatch(logs []*OperationLog) error {
	for _, log := range logs {
		if err := l.LogOperation(log); err != nil {
			return err
		}
	}
	return nil
}

// calculateSQLHash 计算SQL哈希值
func calculateSQLHash(sql string) string {
	h := md5.New()
	h.Write([]byte(sql))
	return hex.EncodeToString(h.Sum(nil))
}

// getOperationCategory 获取操作分类
func getOperationCategory(operationType string) string {
	switch operationType {
	case "SELECT":
		return "DQL"
	case "INSERT", "UPDATE", "DELETE":
		return "DML"
	case "CREATE", "ALTER", "DROP", "TRUNCATE":
		return "DDL"
	case "GRANT", "REVOKE":
		return "DCL"
	case "BEGIN", "COMMIT", "ROLLBACK", "SAVEPOINT":
		return "TCL"
	case "CONNECT", "DISCONNECT":
		return "SESSION"
	default:
		return "OTHER"
	}
}

// sqlStatsWorker SQL统计更新工作线程
func (l *operationLoggerImpl) sqlStatsWorker() {
	defer l.wg.Done()
	if !l.enableSQLStats {
		return
	}

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			l.flushSQLStats()
		case <-l.stopChan:
			l.flushSQLStats()
			return
		}
	}
}

// flushSQLStats 刷新SQL统计到数据库
func (l *operationLoggerImpl) flushSQLStats() {
	l.sqlStatsMutex.Lock()
	stats := make(map[string]*SQLStatistics)
	for k, v := range l.sqlStatsCache {
		stats[k] = v
	}
	l.sqlStatsCache = make(map[string]*SQLStatistics)
	l.sqlStatsMutex.Unlock()

	if len(stats) == 0 {
		return
	}

	tx, err := l.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()

	for _, stat := range stats {
		_, err := tx.Exec(`
			INSERT INTO gateway_sql_statistics (
				sql_hash, sql_template, exec_count, total_exec_time_ms, avg_exec_time_ms,
				min_exec_time_ms, max_exec_time_ms, total_rows_affected, total_rows_returned,
				error_count, last_error_msg, last_error_time, first_seen, last_seen
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				exec_count = exec_count + VALUES(exec_count),
				total_exec_time_ms = total_exec_time_ms + VALUES(total_exec_time_ms),
				avg_exec_time_ms = (total_exec_time_ms + VALUES(total_exec_time_ms)) / (exec_count + VALUES(exec_count)),
				min_exec_time_ms = LEAST(min_exec_time_ms, VALUES(min_exec_time_ms)),
				max_exec_time_ms = GREATEST(max_exec_time_ms, VALUES(max_exec_time_ms)),
				total_rows_affected = total_rows_affected + VALUES(total_rows_affected),
				total_rows_returned = total_rows_returned + VALUES(total_rows_returned),
				error_count = error_count + VALUES(error_count),
				last_error_msg = IF(VALUES(last_error_msg) IS NOT NULL, VALUES(last_error_msg), last_error_msg),
				last_error_time = IF(VALUES(last_error_time) IS NOT NULL, VALUES(last_error_time), last_error_time),
				last_seen = VALUES(last_seen)
		`, stat.SQLHash, stat.SQLTemplate, stat.ExecCount, stat.TotalExecTime, stat.AvgExecTime,
			stat.MinExecTime, stat.MaxExecTime, stat.TotalRowsAffected, stat.TotalRowsReturned,
			stat.ErrorCount, stat.LastErrorMsg, stat.LastErrorTime, stat.FirstSeen, stat.LastSeen)
		if err != nil {
			fmt.Printf("Failed to update SQL statistics: %v\n", err)
		}
	}

	tx.Commit()
}

// UpdateSQLStatistics 更新SQL统计
func (l *operationLoggerImpl) UpdateSQLStatistics(sqlHash string, execTime int64, rowsAffected int64, isError bool) error {
	l.sqlStatsMutex.Lock()
	defer l.sqlStatsMutex.Unlock()

	stat, exists := l.sqlStatsCache[sqlHash]
	if !exists {
		stat = &SQLStatistics{
			SQLHash:   sqlHash,
			FirstSeen: time.Now(),
		}
		l.sqlStatsCache[sqlHash] = stat
	}

	stat.ExecCount++
	stat.TotalExecTime += execTime
	stat.AvgExecTime = stat.TotalExecTime / stat.ExecCount

	if stat.MinExecTime == 0 || execTime < stat.MinExecTime {
		stat.MinExecTime = execTime
	}
	if execTime > stat.MaxExecTime {
		stat.MaxExecTime = execTime
	}

	stat.TotalRowsAffected += rowsAffected
	stat.LastSeen = time.Now()

	if isError {
		stat.ErrorCount++
		stat.LastErrorTime = time.Now()
	}

	return nil
}

// sessionCleanupWorker 会话清理工作线程
func (l *operationLoggerImpl) sessionCleanupWorker() {
	defer l.wg.Done()

	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			l.cleanupInactiveSessions()
		case <-l.stopChan:
			return
		}
	}
}

// cleanupInactiveSessions 清理不活动会话
func (l *operationLoggerImpl) cleanupInactiveSessions() {
	threshold := time.Now().Add(-30 * time.Minute)

	l.sessionMutex.Lock()
	defer l.sessionMutex.Unlock()

	for sessionID, session := range l.sessionCache {
		if session.LastActiveTime.Before(threshold) {
			delete(l.sessionCache, sessionID)

			// 从数据库删除
			l.db.Exec("DELETE FROM gateway_active_sessions WHERE session_id = ?", sessionID)
		}
	}
}

// 实现其他接口方法...

// UpdateConnectionPoolStatus 更新连接池状态
func (l *operationLoggerImpl) UpdateConnectionPoolStatus(status *ConnectionPoolStatus) error {
	_, err := l.db.Exec(`
		INSERT INTO gateway_connection_pool (
			pool_name, pool_type, host, port, db_name,
			total_connections, active_connections, idle_connections, wait_count,
			min_connections, max_connections, max_idle_time, connection_timeout,
			total_acquired, total_released, total_created, total_destroyed,
			connection_errors, timeout_errors, status, last_check_time
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			total_connections = VALUES(total_connections),
			active_connections = VALUES(active_connections),
			idle_connections = VALUES(idle_connections),
			wait_count = VALUES(wait_count),
			total_acquired = total_acquired + VALUES(total_acquired),
			total_released = total_released + VALUES(total_released),
			total_created = total_created + VALUES(total_created),
			total_destroyed = total_destroyed + VALUES(total_destroyed),
			connection_errors = connection_errors + VALUES(connection_errors),
			timeout_errors = timeout_errors + VALUES(timeout_errors),
			status = VALUES(status),
			last_check_time = VALUES(last_check_time),
			updated_at = NOW()
	`, status.PoolName, status.PoolType, status.Host, status.Port, status.DbName,
		status.TotalConnections, status.ActiveConnections, status.IdleConnections, status.WaitCount,
		status.MinConnections, status.MaxConnections, status.MaxIdleTime, status.ConnectionTimeout,
		status.TotalAcquired, status.TotalReleased, status.TotalCreated, status.TotalDestroyed,
		status.ConnectionErrors, status.TimeoutErrors, status.Status, time.Now())

	return err
}

// AddActiveSession 添加活动会话
func (l *operationLoggerImpl) AddActiveSession(session *ActiveSession) error {
	l.sessionMutex.Lock()
	l.sessionCache[session.SessionID] = session
	l.sessionMutex.Unlock()

	_, err := l.db.Exec(`
		INSERT INTO gateway_active_sessions (
			session_id, connection_id, client_ip, client_port, client_app,
			user_name, db_name, status, connect_time, last_active_time
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, session.SessionID, session.ConnectionID, session.ClientIP, session.ClientPort, session.ClientApp,
		session.UserName, session.DbName, "ACTIVE", time.Now(), time.Now())

	return err
}

// UpdateActiveSession 更新活动会话
func (l *operationLoggerImpl) UpdateActiveSession(sessionID string, status string, currentSQL string) error {
	l.sessionMutex.Lock()
	if session, exists := l.sessionCache[sessionID]; exists {
		session.Status = status
		session.CurrentSQL = currentSQL
		session.LastActiveTime = time.Now()
		if currentSQL != "" {
			session.CurrentSQLStartTime = time.Now()
		}
	}
	l.sessionMutex.Unlock()

	_, err := l.db.Exec(`
		UPDATE gateway_active_sessions 
		SET status = ?, current_sql = ?, current_sql_start_time = ?, last_active_time = ?
		WHERE session_id = ?
	`, status, currentSQL, time.Now(), time.Now(), sessionID)

	return err
}

// RemoveActiveSession 移除活动会话
func (l *operationLoggerImpl) RemoveActiveSession(sessionID string) error {
	l.sessionMutex.Lock()
	delete(l.sessionCache, sessionID)
	l.sessionMutex.Unlock()

	_, err := l.db.Exec("DELETE FROM gateway_active_sessions WHERE session_id = ?", sessionID)
	return err
}

// GetOperationLogs 查询操作日志
func (l *operationLoggerImpl) GetOperationLogs(filter OperationLogFilter) ([]*OperationLog, error) {
	query := `SELECT * FROM gateway_operation_log WHERE 1=1`
	args := []interface{}{}

	if filter.SessionID != "" {
		query += " AND session_id = ?"
		args = append(args, filter.SessionID)
	}
	if filter.UserName != "" {
		query += " AND user_name = ?"
		args = append(args, filter.UserName)
	}
	if filter.OperationType != "" {
		query += " AND operation_type = ?"
		args = append(args, filter.OperationType)
	}
	if filter.Status != "" {
		query += " AND status = ?"
		args = append(args, filter.Status)
	}
	if !filter.StartTime.IsZero() {
		query += " AND request_time >= ?"
		args = append(args, filter.StartTime)
	}
	if !filter.EndTime.IsZero() {
		query += " AND request_time <= ?"
		args = append(args, filter.EndTime)
	}
	if filter.MinExecTime > 0 {
		query += " AND exec_time_ms >= ?"
		args = append(args, filter.MinExecTime)
	}
	if filter.MaxExecTime > 0 {
		query += " AND exec_time_ms <= ?"
		args = append(args, filter.MaxExecTime)
	}

	query += " ORDER BY request_time DESC"

	if filter.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, filter.Limit)
		if filter.Offset > 0 {
			query += " OFFSET ?"
			args = append(args, filter.Offset)
		}
	}

	rows, err := l.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []*OperationLog
	for rows.Next() {
		log := &OperationLog{}
		var extraInfoJSON string
		err := rows.Scan(
			&log.ID, &log.SessionID, &log.ConnectionID, &log.ClientIP, &log.ClientPort,
			&log.UserName, &log.DbName, &log.SchemaName,
			&log.OperationType, &log.OperationCategory, &log.SQLText, &log.SQLHash,
			&log.Status, &log.ErrorCode, &log.ErrorMsg,
			&log.AffectedRows, &log.ReturnedRows, &log.ExecTimeMs, &log.ParseTimeMs, &log.WaitTimeMs,
			&log.CPUUsage, &log.MemoryUsage, &log.IOReadBytes, &log.IOWriteBytes,
			&log.RequestTime, &log.ResponseTime, &log.CreatedAt,
			&log.RequestID, &log.TraceID, &extraInfoJSON,
		)
		if err != nil {
			continue
		}
		if extraInfoJSON != "" {
			json.Unmarshal([]byte(extraInfoJSON), &log.ExtraInfo)
		}
		logs = append(logs, log)
	}

	return logs, nil
}

// GetSQLStatistics 获取SQL统计信息
func (l *operationLoggerImpl) GetSQLStatistics(topN int) ([]*SQLStatistics, error) {
	query := `
		SELECT * FROM gateway_sql_statistics 
		ORDER BY exec_count DESC, avg_exec_time_ms DESC 
		LIMIT ?
	`

	rows, err := l.db.Query(query, topN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stats []*SQLStatistics
	for rows.Next() {
		stat := &SQLStatistics{}
		err := rows.Scan(
			&stat.ID, &stat.SQLHash, &stat.SQLTemplate,
			&stat.ExecCount, &stat.TotalExecTime, &stat.AvgExecTime,
			&stat.MinExecTime, &stat.MaxExecTime,
			&stat.TotalRowsAffected, &stat.TotalRowsReturned,
			&stat.ErrorCount, &stat.LastErrorMsg, &stat.LastErrorTime,
			&stat.FirstSeen, &stat.LastSeen, &stat.CreatedAt, &stat.UpdatedAt,
		)
		if err != nil {
			continue
		}
		stats = append(stats, stat)
	}

	return stats, nil
}

// GetActiveSessions 获取活动会话列表
func (l *operationLoggerImpl) GetActiveSessions() ([]*ActiveSession, error) {
	rows, err := l.db.Query(`SELECT * FROM gateway_active_sessions ORDER BY connect_time DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []*ActiveSession
	for rows.Next() {
		session := &ActiveSession{}
		err := rows.Scan(
			&session.SessionID, &session.ConnectionID,
			&session.ClientIP, &session.ClientPort, &session.ClientApp,
			&session.UserName, &session.DbName,
			&session.Status, &session.CurrentSQL, &session.CurrentSQLStartTime,
			&session.TotalQueries, &session.TotalTransactions, &session.TotalExecTimeMs,
			&session.ConnectTime, &session.LastActiveTime, &session.CreatedAt, &session.UpdatedAt,
		)
		if err != nil {
			continue
		}
		sessions = append(sessions, session)
	}

	return sessions, nil
}

// GetConnectionPoolStatus 获取连接池状态
func (l *operationLoggerImpl) GetConnectionPoolStatus(poolName string) (*ConnectionPoolStatus, error) {
	status := &ConnectionPoolStatus{}
	err := l.db.QueryRow(`
		SELECT * FROM gateway_connection_pool WHERE pool_name = ?
	`, poolName).Scan(
		&status.ID, &status.PoolName, &status.PoolType,
		&status.Host, &status.Port, &status.DbName,
		&status.TotalConnections, &status.ActiveConnections, &status.IdleConnections, &status.WaitCount,
		&status.MinConnections, &status.MaxConnections, &status.MaxIdleTime, &status.ConnectionTimeout,
		&status.TotalAcquired, &status.TotalReleased, &status.TotalCreated, &status.TotalDestroyed,
		&status.ConnectionErrors, &status.TimeoutErrors,
		&status.Status, &status.LastCheckTime, &status.CreatedAt, &status.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	return status, err
}

// Stop 停止日志记录器
func (l *operationLoggerImpl) Stop() {
	close(l.stopChan)
	l.wg.Wait()
	close(l.logChan)
}
