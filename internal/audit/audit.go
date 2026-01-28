package audit

import (
	"sync"
	"time"

	dm "dm"

	"dm-gateway/internal/logging"
)

// Entry represents a high-level operation record for auditing.
type Entry struct {
	Timestamp       time.Time
	RequestID       string
	KeyID           string
	KeyType         string
	Remote          string
	UserAgent       string
	Operation       string
	Table           string
	SQLText         string
	SQLHash         string
	ParamsPreview   map[string]interface{}
	DurationMs      int64
	QueueWaitMs     int64
	TimeoutMs       int
	Success         bool
	ErrorCode       string
	ErrorDetail     string
	RowsAffected    int64
	HasRowsAffected bool
	RowsReturned    int
	HasRowsReturned bool
}

type ringBuffer struct {
	items    []Entry
	next     int
	filled   bool
	capacity int
}

var (
	mu       sync.RWMutex
	buffer   ringBuffer
	dmLogger dm.OperationLogger
)

// Configure initializes the in-memory buffer size for recent entries.
// Set capacity <= 0 to disable buffering.
func Configure(capacity int) {
	mu.Lock()
	defer mu.Unlock()

	if capacity <= 0 {
		buffer = ringBuffer{}
		return
	}

	buffer = ringBuffer{
		items:    make([]Entry, capacity),
		next:     0,
		filled:   false,
		capacity: capacity,
	}
}

// SetDMLogger wires a DM operation logger for persistence.
func SetDMLogger(logger dm.OperationLogger) {
	mu.Lock()
	dmLogger = logger
	mu.Unlock()
}

// Record stores the entry in memory (if configured) and forwards it to the DM operation logger.
func Record(entry Entry) {
	var logger dm.OperationLogger

	mu.Lock()
	if buffer.capacity > 0 {
		buffer.items[buffer.next] = entry
		buffer.next = (buffer.next + 1) % buffer.capacity
		if buffer.next == 0 {
			buffer.filled = true
		}
	}
	logger = dmLogger
	mu.Unlock()

	if logger != nil {
		opLog := entry.toOperationLog()
		if err := logger.LogOperation(opLog); err != nil {
			logging.Warnw("operation_log_db_failed", "error", err, "request_id", entry.RequestID)
		}
	}
}

// RecentEntries returns a copy of buffered entries ordered from oldest to newest.
// Returns nil when buffering is disabled.
func RecentEntries() []Entry {
	mu.RLock()
	defer mu.RUnlock()

	if buffer.capacity == 0 {
		return nil
	}

	var result []Entry
	if !buffer.filled {
		result = append(result, buffer.items[:buffer.next]...)
	} else {
		result = append(result, buffer.items[buffer.next:]...)
		result = append(result, buffer.items[:buffer.next]...)
	}
	return append([]Entry(nil), result...)
}

func (e Entry) toOperationLog() *dm.OperationLog {
	status := "SUCCESS"
	if !e.Success {
		status = "FAILED"
	}

	extra := map[string]interface{}{
		"params_preview": e.ParamsPreview,
		"queue_wait_ms":  e.QueueWaitMs,
		"timeout_ms":     e.TimeoutMs,
		"remote":         e.Remote,
		"user_agent":     e.UserAgent,
	}

	return &dm.OperationLog{
		SessionID:         e.KeyID,
		ClientIP:          e.Remote,
		OperationType:     e.Operation,
		OperationCategory: dmCategoryForOperation(e.Operation),
		SQLText:           e.SQLText,
		SQLHash:           e.SQLHash,
		Status:            status,
		ErrorCode:         e.ErrorCode,
		ErrorMsg:          e.ErrorDetail,
		AffectedRows:      e.RowsAffected,
		ReturnedRows:      int64(e.RowsReturned),
		ExecTimeMs:        e.DurationMs,
		RequestTime:       e.Timestamp,
		ResponseTime:      e.Timestamp.Add(time.Duration(e.DurationMs) * time.Millisecond),
		RequestID:         e.RequestID,
		ExtraInfo:         extra,
	}
}

func dmCategoryForOperation(op string) string {
	switch op {
	case "SELECT":
		return "DQL"
	case "INSERT", "UPDATE", "DELETE", "MERGE", "TRUNCATE":
		return "DML"
	case "CREATE_TABLE", "ALTER_TABLE", "DROP_TABLE", "CREATE_INDEX", "DDL":
		return "DDL"
	default:
		return "OTHER"
	}
}
