/*
 * Copyright (c) 2000-2018, 达梦数据库有限公司.
 * All rights reserved.
 */
package dm

import (
	"context"
	"database/sql/driver"
	"fmt"
	"strings"
	"time"
)

// 全局操作日志记录器实例
var globalOperationLogger OperationLogger

// SetOperationLogger 设置全局操作日志记录器
func SetOperationLogger(logger OperationLogger) {
	globalOperationLogger = logger
}

// GetOperationLogger 获取全局操作日志记录器
func GetOperationLogger() OperationLogger {
	return globalOperationLogger
}

// DmConnectionWithLogger 带日志记录功能的连接包装器
type DmConnectionWithLogger struct {
	*DmConnection
	logger OperationLogger
}

// WrapConnectionWithLogger 包装连接以添加日志记录功能
func WrapConnectionWithLogger(conn *DmConnection, logger OperationLogger) *DmConnectionWithLogger {
	return &DmConnectionWithLogger{
		DmConnection: conn,
		logger:       logger,
	}
}

// 记录连接操作
func (dc *DmConnectionWithLogger) logConnect() {
	if dc.logger == nil {
		return
	}
	
	session := &ActiveSession{
		SessionID:    fmt.Sprintf("0x%x", dc.SessionID),
		ConnectionID: fmt.Sprintf("conn-%d", dc.SessionID),
		ClientIP:     dc.LastLoginIP,
		UserName:     dc.Schema,
		DbName:       dc.DbName,
		Status:       "ACTIVE",
		ConnectTime:  time.Now(),
	}
	
	dc.logger.AddActiveSession(session)
	
	log := &OperationLog{
		SessionID:     session.SessionID,
		ConnectionID:  session.ConnectionID,
		ClientIP:      dc.LastLoginIP,
		UserName:      dc.Schema,
		DbName:        dc.DbName,
		OperationType: "CONNECT",
		Status:        "SUCCESS",
		RequestTime:   time.Now(),
		ResponseTime:  time.Now(),
	}
	
	dc.logger.LogOperation(log)
}

// 记录断开连接操作
func (dc *DmConnectionWithLogger) logDisconnect() {
	if dc.logger == nil {
		return
	}
	
	sessionID := fmt.Sprintf("0x%x", dc.SessionID)
	dc.logger.RemoveActiveSession(sessionID)
	
	log := &OperationLog{
		SessionID:     sessionID,
		ConnectionID:  fmt.Sprintf("conn-%d", dc.SessionID),
		ClientIP:      dc.LastLoginIP,
		UserName:      dc.Schema,
		DbName:        dc.DbName,
		OperationType: "DISCONNECT",
		Status:        "SUCCESS",
		RequestTime:   time.Now(),
		ResponseTime:  time.Now(),
	}
	
	dc.logger.LogOperation(log)
}

// 记录SQL执行操作
func (dc *DmConnectionWithLogger) logSQL(sql string, operationType string, startTime time.Time, err error, affectedRows int64) {
	if dc.logger == nil {
		return
	}
	
	endTime := time.Now()
	execTime := endTime.Sub(startTime).Milliseconds()
	
	status := "SUCCESS"
	errorMsg := ""
	errorCode := ""
	if err != nil {
		status = "FAILED"
		errorMsg = err.Error()
		if dmErr, ok := err.(*DmError); ok {
			errorCode = fmt.Sprintf("%d", dmErr.ErrCode)
		}
	}
	
	log := &OperationLog{
		SessionID:     fmt.Sprintf("0x%x", dc.SessionID),
		ConnectionID:  fmt.Sprintf("conn-%d", dc.SessionID),
		ClientIP:      dc.LastLoginIP,
		UserName:      dc.Schema,
		DbName:        dc.DbName,
		SchemaName:    dc.Schema,
		OperationType: operationType,
		SQLText:       sql,
		Status:        status,
		ErrorCode:     errorCode,
		ErrorMsg:      errorMsg,
		AffectedRows:  affectedRows,
		ExecTimeMs:    execTime,
		RequestTime:   startTime,
		ResponseTime:  endTime,
	}
	
	// 更新会话状态
	sessionID := fmt.Sprintf("0x%x", dc.SessionID)
	dc.logger.UpdateActiveSession(sessionID, "EXECUTING", sql)
	
	dc.logger.LogOperation(log)
	
	// 执行完成后更新会话状态
	dc.logger.UpdateActiveSession(sessionID, "IDLE", "")
}

// 覆盖原有的执行方法，添加日志记录

func (dc *DmConnectionWithLogger) exec(query string, args []driver.Value) (*DmResult, error) {
	startTime := time.Now()
	
	// 判断SQL类型
	operationType := getOperationType(query)
	
	// 调用原始方法
	result, err := dc.DmConnection.exec(query, args)
	
	// 记录日志
	affectedRows := int64(0)
	if result != nil && err == nil {
		affectedRows, _ = result.RowsAffected()
	}
	
	dc.logSQL(query, operationType, startTime, err, affectedRows)
	
	return result, err
}

func (dc *DmConnectionWithLogger) execContext(ctx context.Context, query string, args []driver.NamedValue) (*DmResult, error) {
	startTime := time.Now()
	
	// 判断SQL类型
	operationType := getOperationType(query)
	
	// 调用原始方法
	result, err := dc.DmConnection.execContext(ctx, query, args)
	
	// 记录日志
	affectedRows := int64(0)
	if result != nil && err == nil {
		affectedRows, _ = result.RowsAffected()
	}
	
	dc.logSQL(query, operationType, startTime, err, affectedRows)
	
	return result, err
}

func (dc *DmConnectionWithLogger) query(query string, args []driver.Value) (*DmRows, error) {
	startTime := time.Now()
	
	// 调用原始方法
	rows, err := dc.DmConnection.query(query, args)
	
	// 记录日志
	dc.logSQL(query, "SELECT", startTime, err, 0)
	
	return rows, err
}

func (dc *DmConnectionWithLogger) queryContext(ctx context.Context, query string, args []driver.NamedValue) (*DmRows, error) {
	startTime := time.Now()
	
	// 调用原始方法
	rows, err := dc.DmConnection.queryContext(ctx, query, args)
	
	// 记录日志
	dc.logSQL(query, "SELECT", startTime, err, 0)
	
	return rows, err
}

func (dc *DmConnectionWithLogger) begin() (*DmConnection, error) {
	startTime := time.Now()
	
	// 调用原始方法
	conn, err := dc.DmConnection.begin()
	
	// 记录日志
	dc.logSQL("BEGIN", "BEGIN", startTime, err, 0)
	
	// 包装返回的连接
	if conn != nil && err == nil {
		wrappedConn := WrapConnectionWithLogger(conn, dc.logger)
		return wrappedConn.DmConnection, nil
	}
	
	return conn, err
}

func (dc *DmConnectionWithLogger) beginTx(ctx context.Context, opts driver.TxOptions) (*DmConnection, error) {
	startTime := time.Now()
	
	// 调用原始方法
	conn, err := dc.DmConnection.beginTx(ctx, opts)
	
	// 记录日志
	dc.logSQL("BEGIN", "BEGIN", startTime, err, 0)
	
	// 包装返回的连接
	if conn != nil && err == nil {
		wrappedConn := WrapConnectionWithLogger(conn, dc.logger)
		return wrappedConn.DmConnection, nil
	}
	
	return conn, err
}

func (dc *DmConnectionWithLogger) commit() error {
	startTime := time.Now()
	
	// 调用原始方法
	err := dc.DmConnection.commit()
	
	// 记录日志
	dc.logSQL("COMMIT", "COMMIT", startTime, err, 0)
	
	return err
}

func (dc *DmConnectionWithLogger) rollback() error {
	startTime := time.Now()
	
	// 调用原始方法
	err := dc.DmConnection.rollback()
	
	// 记录日志
	dc.logSQL("ROLLBACK", "ROLLBACK", startTime, err, 0)
	
	return err
}

func (dc *DmConnectionWithLogger) close() error {
	// 记录断开连接
	dc.logDisconnect()
	
	// 调用原始方法
	return dc.DmConnection.close()
}

// getOperationType 从SQL语句判断操作类型
func getOperationType(sql string) string {
	sql = strings.TrimSpace(strings.ToUpper(sql))
	
	if strings.HasPrefix(sql, "SELECT") {
		return "SELECT"
	} else if strings.HasPrefix(sql, "INSERT") {
		return "INSERT"
	} else if strings.HasPrefix(sql, "UPDATE") {
		return "UPDATE"
	} else if strings.HasPrefix(sql, "DELETE") {
		return "DELETE"
	} else if strings.HasPrefix(sql, "CREATE") {
		return "CREATE"
	} else if strings.HasPrefix(sql, "ALTER") {
		return "ALTER"
	} else if strings.HasPrefix(sql, "DROP") {
		return "DROP"
	} else if strings.HasPrefix(sql, "TRUNCATE") {
		return "TRUNCATE"
	} else if strings.HasPrefix(sql, "BEGIN") {
		return "BEGIN"
	} else if strings.HasPrefix(sql, "COMMIT") {
		return "COMMIT"
	} else if strings.HasPrefix(sql, "ROLLBACK") {
		return "ROLLBACK"
	} else if strings.HasPrefix(sql, "GRANT") {
		return "GRANT"
	} else if strings.HasPrefix(sql, "REVOKE") {
		return "REVOKE"
	} else if strings.HasPrefix(sql, "CALL") || strings.HasPrefix(sql, "EXEC") {
		return "PROCEDURE"
	} else {
		return "OTHER"
	}
}

// ConnectionPoolMonitor 连接池监控器
type ConnectionPoolMonitor struct {
	logger       OperationLogger
	poolName     string
	host         string
	port         int
	dbName       string
	ticker       *time.Ticker
	stopChan     chan struct{}
}

// NewConnectionPoolMonitor 创建连接池监控器
func NewConnectionPoolMonitor(logger OperationLogger, poolName string, host string, port int, dbName string) *ConnectionPoolMonitor {
	return &ConnectionPoolMonitor{
		logger:   logger,
		poolName: poolName,
		host:     host,
		port:     port,
		dbName:   dbName,
		stopChan: make(chan struct{}),
	}
}

// Start 启动监控
func (m *ConnectionPoolMonitor) Start(interval time.Duration) {
	m.ticker = time.NewTicker(interval)
	go func() {
		for {
			select {
			case <-m.ticker.C:
				m.collectMetrics()
			case <-m.stopChan:
				return
			}
		}
	}()
}

// Stop 停止监控
func (m *ConnectionPoolMonitor) Stop() {
	if m.ticker != nil {
		m.ticker.Stop()
	}
	close(m.stopChan)
}

// collectMetrics 收集连接池指标
func (m *ConnectionPoolMonitor) collectMetrics() {
	// 这里需要根据实际的连接池实现来获取指标
	// 以下是示例代码
	
	status := &ConnectionPoolStatus{
		PoolName:          m.poolName,
		PoolType:          "DM",
		Host:              m.host,
		Port:              m.port,
		DbName:            m.dbName,
		TotalConnections:  10,  // 示例值，需要从实际连接池获取
		ActiveConnections: 5,   // 示例值
		IdleConnections:   5,   // 示例值
		WaitCount:         0,   // 示例值
		Status:            "ACTIVE",
		LastCheckTime:     time.Now(),
	}
	
	m.logger.UpdateConnectionPoolStatus(status)
}

// LoggingConfig 日志配置
type LoggingConfig struct {
	Enabled       bool          // 是否启用日志
	BatchSize     int           // 批量写入大小
	FlushInterval time.Duration // 刷新间隔
	WorkerCount   int           // 工作线程数
	ChanSize      int           // 通道缓冲大小
	LogLevel      string        // 日志级别
	LogSlowSQL    bool          // 是否记录慢SQL
	SlowSQLTime   int64         // 慢SQL阈值(毫秒)
}

// DefaultLoggingConfig 默认日志配置
func DefaultLoggingConfig() *LoggingConfig {
	return &LoggingConfig{
		Enabled:       true,
		BatchSize:     100,
		FlushInterval: 5 * time.Second,
		WorkerCount:   2,
		ChanSize:      10000,
		LogLevel:      "INFO",
		LogSlowSQL:    true,
		SlowSQLTime:   1000, // 1秒
	}
}