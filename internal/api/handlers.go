package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	dm "dm"
	"dm-gateway/internal/audit"
	"dm-gateway/internal/cache"
	"dm-gateway/internal/config"
	"dm-gateway/internal/db"
	"dm-gateway/internal/logging"
	"dm-gateway/internal/models"
	"dm-gateway/internal/security"
	"dm-gateway/internal/version"
)

type Handler struct {
	cfg                config.Config
	requestSlots       chan struct{}
	maxResultRows      int
	maxCacheEntryRows  int
	maxRequestBodySize int64
	startTime          time.Time
}

func NewHandler(cfg config.Config) *Handler {
	var slots chan struct{}
	if cfg.MaxConcurrentRequests > 0 {
		slots = make(chan struct{}, cfg.MaxConcurrentRequests)
	}
	maxRows := cfg.MaxResultRows
	if maxRows < 0 {
		maxRows = 0
	}
	maxCacheRows := cfg.MaxCacheEntryRows
	if maxCacheRows <= 0 {
		maxCacheRows = 500 // default
	}
	maxBodySize := cfg.MaxRequestBodySize
	if maxBodySize <= 0 {
		maxBodySize = 1048576 // 1MB default
	}
	if cfg.EnableResultCache {
		cache.SetMaxEntryRows(cfg.MaxCacheEntryRows)
		cache.Init(cfg.ResultCacheMaxEntries, cfg.ResultCacheTTL)
	}

	return &Handler{
		cfg:                cfg,
		requestSlots:       slots,
		maxResultRows:      maxRows,
		maxCacheEntryRows:  maxCacheRows,
		maxRequestBodySize: maxBodySize,
		startTime:          time.Now(),
	}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/health", security.RequireAuth(h.cfg, h.handleHealth))
	mux.HandleFunc("/health/detail", security.RequireAuth(h.cfg, h.handleHealthDetail))
	mux.HandleFunc("/db", security.RequireAuth(h.cfg, h.handleDB))
	mux.HandleFunc("/init", security.RequireAuth(h.cfg, h.handleInit))
	mux.HandleFunc("/meta/tables", security.RequireAuth(h.cfg, h.handleMeta))
}

func (h *Handler) acquireRequestSlot() bool {
	if h.requestSlots == nil {
		return true
	}
	select {
	case h.requestSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (h *Handler) releaseRequestSlot() {
	if h.requestSlots == nil {
		return
	}
	select {
	case <-h.requestSlots:
	default:
	}
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/health_method_not_allowed", "method", r.Method, "remote", r.RemoteAddr, "key_id", ai.KeyID)
		}
		return
	}

	start := time.Now()
	ctx, cancel := db.WithTimeout(r.Context())
	defer cancel()

	err := db.Ping(ctx)
	resp := models.HealthResponse{
		OK:      err == nil,
		Message: "Gateway ready",
	}
	if err != nil {
		resp.Message = fmt.Sprintf("Gateway error: %v", err)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)

	if logging.RequestLoggingEnabled() {
		ai := security.GetAuthInfo(r.Context())
		logging.Infow("/health",
			"ok", resp.OK,
			"duration_ms", time.Since(start).Milliseconds(),
			"remote", r.RemoteAddr,
			"ua", r.UserAgent(),
			"key_id", ai.KeyID,
			"key_type", ai.KeyType,
		)
	}
}

func (h *Handler) handleHealthDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/health/detail_method_not_allowed", "method", r.Method, "remote", r.RemoteAddr, "key_id", ai.KeyID)
		}
		return
	}

	start := time.Now()
	ctx, cancel := db.WithTimeout(r.Context())
	defer cancel()

	// DB health check
	dbOK := true
	dbMessage := "Connected"
	if err := db.Ping(ctx); err != nil {
		dbOK = false
		dbMessage = err.Error()
	}

	// Connection pool stats
	poolStats := db.GetStats()

	// Stmt cache stats
	stmtCacheStats := db.GetStmtCacheStats()

	// Result cache stats
	resultCacheStats := cache.Stats()

	// Runtime info
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	uptime := time.Since(h.startTime)

	detail := map[string]interface{}{
		"status": func() string {
			if dbOK {
				return "healthy"
			}
			return "degraded"
		}(),
		"version": map[string]interface{}{
			"version": version.Version,
			"commit":  version.Commit,
			"date":    version.Date,
		},
		"uptime": map[string]interface{}{
			"seconds":    int64(uptime.Seconds()),
			"human":      uptime.Round(time.Second).String(),
			"started_at": h.startTime.Format(time.RFC3339),
		},
		"database": map[string]interface{}{
			"ok":      dbOK,
			"message": dbMessage,
		},
		"connection_pool": map[string]interface{}{
			"max_open":     poolStats.MaxOpenConnections,
			"open":         poolStats.OpenConnections,
			"in_use":       poolStats.InUse,
			"idle":         poolStats.Idle,
			"wait_count":   poolStats.WaitCount,
			"wait_duration": poolStats.WaitDuration.String(),
		},
		"stmt_cache":   stmtCacheStats,
		"result_cache": resultCacheStats,
		"runtime": map[string]interface{}{
			"goroutines":      runtime.NumGoroutine(),
			"cpu_cores":       runtime.NumCPU(),
			"go_version":      runtime.Version(),
			"heap_alloc_mb":   float64(memStats.HeapAlloc) / 1024 / 1024,
			"heap_sys_mb":     float64(memStats.HeapSys) / 1024 / 1024,
			"gc_pause_total_ms": float64(memStats.PauseTotalNs) / 1e6,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)

	if logging.RequestLoggingEnabled() {
		ai := security.GetAuthInfo(r.Context())
		logging.Infow("/health/detail",
			"db_ok", dbOK,
			"duration_ms", time.Since(start).Milliseconds(),
			"remote", r.RemoteAddr,
			"key_id", ai.KeyID,
		)
	}
}

func (h *Handler) handleDB(w http.ResponseWriter, r *http.Request) {
	requestID := h.ensureRequestID(r)

	if r.Method != http.MethodPost {
		h.setRequestIDHeader(w, requestID)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/db_method_not_allowed", "method", r.Method, "remote", r.RemoteAddr, "key_id", ai.KeyID, "request_id", requestID)
		}
		return
	}

	queueStart := time.Now()
	if !h.acquireRequestSlot() {
		h.setRequestIDHeader(w, requestID)
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/db_rate_limited", "remote", r.RemoteAddr, "key_id", ai.KeyID, "request_id", requestID)
		}
		return
	}
	defer h.releaseRequestSlot()
	queueWaitMs := time.Since(queueStart).Milliseconds()

	// Limit request body size to prevent memory exhaustion
	r.Body = http.MaxBytesReader(w, r.Body, h.maxRequestBodySize)

	decoder := json.NewDecoder(r.Body)
	decoder.UseNumber()

	var req models.DbRequest
	if err := decoder.Decode(&req); err != nil {
		h.setRequestIDHeader(w, requestID)
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/db_invalid_json", "remote", r.RemoteAddr, "error", err, "key_id", ai.KeyID, "request_id", requestID)
		}
		return
	}

	if req.SQL == "" {
		h.setRequestIDHeader(w, requestID)
		http.Error(w, "SQL is required", http.StatusBadRequest)
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/db_missing_sql", "remote", r.RemoteAddr, "key_id", ai.KeyID, "request_id", requestID)
		}
		return
	}

	h.setRequestIDHeader(w, requestID)

	start := time.Now()
	// apply per-request timeout override when provided
	timeoutMs := h.cfg.QueryTimeoutMs
	if req.Options != nil && req.Options.TimeoutMs > 0 {
		timeoutMs = req.Options.TimeoutMs
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()

	meta := ExtractSQLMeta(req.SQL)
	normalizedParams := normalizeParams(req.Params)
	sqlHash := hashSQL(req.SQL)

	// authorization for write ops when not readonly
	isSelect := isSelectStatement(req.SQL, meta.Op)
	if !isSelect {
		if h.cfg.ReadOnly {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(models.DbResponse{Success: false, Message: "Write operations disabled (READ_ONLY=true)"})
			if logging.RequestLoggingEnabled() {
				ai := security.GetAuthInfo(r.Context())
				logging.Warnw("/db_write_forbidden_readonly", "remote", r.RemoteAddr, "key_id", ai.KeyID, "request_id", requestID)
			}
			return
		}
		providedKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if h.cfg.APIKeyWrite != "" && providedKey != h.cfg.APIKeyWrite {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(models.DbResponse{Success: false, Message: "Write operations require write key"})
			if logging.RequestLoggingEnabled() {
				ai := security.GetAuthInfo(r.Context())
				logging.Warnw("/db_write_forbidden_wrong_key", "remote", r.RemoteAddr, "key_id", ai.KeyID, "request_id", requestID)
			}
			return
		}
	}

	cachedHit := false
	var resp models.DbResponse

	// Check cache for SELECT queries
	if isSelect && h.cfg.EnableResultCache {
		if cached, ok := cache.Get(req.SQL, normalizedParams, req.Options); ok {
			cachedHit = true
			resp = cached
		}
	}

	if !cachedHit {
		resp = h.executeSQL(ctx, req, isSelect, normalizedParams)

		// Cache successful SELECT results (only if within row limit)
		if isSelect && resp.Success && h.cfg.EnableResultCache {
			if cache.ShouldCache(resp, h.maxCacheEntryRows) {
				cache.Set(req.SQL, normalizedParams, req.Options, resp)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if cachedHit {
		w.Header().Set("X-Cache-Hit", "true")
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Infow("/db_cache_hit",
				"remote", r.RemoteAddr,
				"key_id", ai.KeyID,
				"request_id", requestID,
				"sql_hash", sqlHash,
			)
		}
	}
	json.NewEncoder(w).Encode(resp)

	duration := time.Since(start)
	slow := duration.Milliseconds() > int64(logging.SlowQueryThresholdMs())
	logging.IncrementRequests(!resp.Success, slow)

	payloadPreview := h.buildPayloadPreview(meta, normalizedParams)

	if logging.RequestLoggingEnabled() {
		// avoid logging full SQL; log basic metadata
		paramsLen := 0
		if req.Params != nil {
			paramsLen = len(req.Params)
		}
		limit := 0
		if req.Options != nil {
			limit = req.Options.Limit
		}
		ai := security.GetAuthInfo(r.Context())
		op := opOrDefault(meta.Op, isSelect)

		logging.Infow("/db",
			"success", resp.Success,
			"select", isSelect,
			"params_len", paramsLen,
			"limit", limit,
			"count", func() int {
				if resp.Count != nil {
					return *resp.Count
				}
				return 0
			}(),
			"affected", func() int64 {
				if resp.Affected != nil {
					return *resp.Affected
				}
				return 0
			}(),
			"op", meta.Op,
			"table", func() string {
				if len(meta.Tables) > 0 {
					return meta.Tables[0]
				}
				return ""
			}(),
			"cols", func() int {
				if len(meta.Cols) > 0 {
					return len(meta.Cols)
				}
				return 0
			}(),
			"duration_ms", duration.Milliseconds(),
			"remote", r.RemoteAddr,
			"ua", r.UserAgent(),
			"key_id", ai.KeyID,
			"key_type", ai.KeyType,
			"request_id", requestID,
			"sql_hash", sqlHash,
			"timeout_ms", timeoutMs,
			"queue_wait_ms", queueWaitMs,
			"payload_preview", payloadPreview,
			"op", op,
		)
	}

	ai := security.GetAuthInfo(r.Context())
	audit.Record(audit.Entry{
		Timestamp:       start,
		RequestID:       requestID,
		KeyID:           ai.KeyID,
		KeyType:         ai.KeyType,
		Remote:          r.RemoteAddr,
		UserAgent:       r.UserAgent(),
		Operation:       opOrDefault(meta.Op, isSelect),
		Table:           firstTable(meta),
		SQLText:         req.SQL,
		SQLHash:         sqlHash,
		ParamsPreview:   payloadPreview,
		DurationMs:      duration.Milliseconds(),
		QueueWaitMs:     queueWaitMs,
		TimeoutMs:       timeoutMs,
		Success:         resp.Success,
		ErrorCode:       resp.ErrorCode,
		ErrorDetail:     resp.ErrorDetail,
		RowsAffected:    valueOrZero(resp.Affected),
		HasRowsAffected: resp.Affected != nil,
		RowsReturned:    valueOrZeroInt(resp.Count),
		HasRowsReturned: resp.Count != nil,
	})
}

func isSelectStatement(sql string, parsedOp string) bool {
	if strings.EqualFold(parsedOp, "SELECT") {
		return true
	}
	switch strings.ToUpper(parsedOp) {
	case "INSERT", "UPDATE", "DELETE", "CREATE_TABLE", "ALTER_TABLE", "DROP_TABLE", "MERGE", "TRUNCATE", "CREATE_INDEX":
		return false
	}
	normalized := normalizeSQL(sql)
	if normalized == "" {
		return false
	}
	upper := strings.ToUpper(normalized)
	if strings.HasPrefix(upper, "SELECT") {
		return true
	}
	if strings.HasPrefix(upper, "WITH") {
		if containsKeyword(upper, "INSERT") || containsKeyword(upper, "UPDATE") || containsKeyword(upper, "DELETE") || containsKeyword(upper, "MERGE") || containsKeyword(upper, "TRUNCATE") {
			return false
		}
		return true
	}
	return false
}

func (h *Handler) executeSQL(ctx context.Context, req models.DbRequest, isSelect bool, args []interface{}) models.DbResponse {
	if isSelect {
		return h.handleQuery(ctx, req, args)
	}
	return h.handleExec(ctx, req, args)
}

func (h *Handler) handleQuery(ctx context.Context, req models.DbRequest, args []interface{}) models.DbResponse {
	gatewayLimit := h.maxResultRows
	requestLimit := 0
	if req.Options != nil && req.Options.Limit > 0 {
		requestLimit = req.Options.Limit
	}
	effectiveLimit := 0
	if gatewayLimit > 0 {
		effectiveLimit = gatewayLimit
	}
	if requestLimit > 0 && (effectiveLimit == 0 || requestLimit < effectiveLimit) {
		effectiveLimit = requestLimit
	}
	truncated := false

	// Use cached prepared statements for better performance
	rows, err := db.QueryWithCache(ctx, req.SQL, args...)
	if err != nil {
		return models.DbResponse{
			Success:     false,
			Message:     "Database operation failed",
			ErrorDetail: err.Error(),
		}
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return models.DbResponse{
			Success:     false,
			Message:     "Failed to get columns",
			ErrorDetail: err.Error(),
		}
	}

	values := make([]interface{}, len(columns))
	valuePtrs := make([]interface{}, len(columns))
	for i := range values {
		valuePtrs[i] = &values[i]
	}

	initialCap := effectiveLimit
	if initialCap <= 0 {
		initialCap = 16
	}
	data := make([]map[string]interface{}, 0, initialCap)
	count := 0

	for rows.Next() {
		// 应用limit
		if effectiveLimit > 0 && count >= effectiveLimit {
			truncated = true
			break
		}

		if err := rows.Scan(valuePtrs...); err != nil {
			return models.DbResponse{
				Success:     false,
				Message:     "Failed to scan row",
				ErrorDetail: err.Error(),
			}
		}

		row := make(map[string]interface{}, len(columns))
		for i, col := range columns {
			row[col] = normalizeDBValue(values[i])
		}
		data = append(data, row)
		count++
	}

	if err := rows.Err(); err != nil {
		return models.DbResponse{
			Success:     false,
			Message:     "Row iteration error",
			ErrorDetail: err.Error(),
		}
	}

	if len(data) == 0 {
		data = nil
	}

	message := fmt.Sprintf("Query returned %d rows", count)
	if truncated && effectiveLimit > 0 {
		message = fmt.Sprintf("Query returned %d rows (limited to %d rows)", count, effectiveLimit)
		logging.Warnw("query_result_truncated",
			"limit", effectiveLimit,
			"request_limit", requestLimit,
			"gateway_limit", gatewayLimit,
		)
	}

	return models.DbResponse{
		Success: true,
		Message: message,
		Data:    data,
		Count:   &count,
	}
}

func normalizeParams(params []interface{}) []interface{} {
	out := make([]interface{}, len(params))
	for i, v := range params {
		out[i] = normalizeJSONValue(v)
	}
	return out
}

func normalizeJSONValue(v interface{}) interface{} {
	switch val := v.(type) {
	case json.Number:
		str := val.String()
		if !strings.ContainsAny(str, ".eE") {
			if ival, err := val.Int64(); err == nil {
				return ival
			}
		}
		return str
	case []interface{}:
		return normalizeParams(val)
	case map[string]interface{}:
		for k, inner := range val {
			val[k] = normalizeJSONValue(inner)
		}
		return val
	default:
		return v
	}
}

func normalizeDBValue(val interface{}) interface{} {
	normalized, err := convertDMValue(val)
	if err != nil {
		logging.Warnw("dm_value_convert_failed", "error", err)
		return nil
	}
	return normalized
}

func convertDMValue(val interface{}) (interface{}, error) {
	switch v := val.(type) {
	case nil:
		return nil, nil
	case []byte:
		return string(v), nil
	case dm.DmBlob:
		if !v.Valid {
			return nil, nil
		}
		return readBlob(&v)
	case *dm.DmBlob:
		if v == nil || !v.Valid {
			return nil, nil
		}
		return readBlob(v)
	case dm.DmClob:
		if !v.Valid {
			return nil, nil
		}
		return readClob(&v)
	case *dm.DmClob:
		if v == nil || !v.Valid {
			return nil, nil
		}
		return readClob(v)
	case dm.DmTimestamp:
		if !v.Valid {
			return nil, nil
		}
		return v.ToTime().Format(time.RFC3339Nano), nil
	case *dm.DmTimestamp:
		if v == nil || !v.Valid {
			return nil, nil
		}
		return v.ToTime().Format(time.RFC3339Nano), nil
	case dm.DmDecimal:
		if !v.Valid {
			return nil, nil
		}
		return v.String(), nil
	case *dm.DmDecimal:
		if v == nil || !v.Valid {
			return nil, nil
		}
		return v.String(), nil
	default:
		return val, nil
	}
}

func readClob(clob *dm.DmClob) (string, error) {
	if clob == nil {
		return "", nil
	}

	length, err := clob.GetLength()
	if err != nil {
		return "", err
	}
	if length == 0 {
		return "", nil
	}

	const chunkSize = 8192

	var builder strings.Builder
	pos := 1
	remaining := length

	for remaining > 0 {
		chunkLen := chunkSize
		if remaining < int64(chunkLen) {
			chunkLen = int(remaining)
		}

		segment, readErr := clob.ReadString(pos, chunkLen)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return builder.String(), readErr
		}

		builder.WriteString(segment)
		consumed := int64(utf8.RuneCountInString(segment))
		if consumed == 0 {
			break
		}

		remaining -= consumed
		pos += int(consumed)

		if errors.Is(readErr, io.EOF) {
			break
		}
	}

	return builder.String(), nil
}

func readBlob(blob *dm.DmBlob) ([]byte, error) {
	if blob == nil {
		return nil, nil
	}

	length, err := blob.GetLength()
	if err != nil {
		return nil, err
	}
	if length <= 0 {
		return []byte{}, nil
	}
	if int64(int(length)) != length {
		return nil, fmt.Errorf("dm blob too large: %d bytes", length)
	}

	size := int(length)
	buf := make([]byte, size)
	total := 0

	for total < size {
		n, readErr := blob.Read(buf[total:])
		total += n
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return nil, readErr
		}
	}

	return buf[:total], nil
}

func (h *Handler) handleExec(ctx context.Context, req models.DbRequest, args []interface{}) models.DbResponse {
	// Use cached prepared statements for better performance
	result, err := db.ExecWithCache(ctx, req.SQL, args...)
	if err != nil {
		return models.DbResponse{
			Success:     false,
			Message:     "Database operation failed",
			ErrorDetail: err.Error(),
		}
	}

	affected, err := result.RowsAffected()
	if err != nil {
		logging.Warnw("rows_affected_unavailable", "error", err)
		affected = -1
	}

	sqlUpper := strings.ToUpper(strings.TrimSpace(req.SQL))
	var message string
	if strings.HasPrefix(sqlUpper, "INSERT") || strings.HasPrefix(sqlUpper, "UPDATE") || strings.HasPrefix(sqlUpper, "DELETE") {
		message = fmt.Sprintf("Operation completed, %d rows affected", affected)
	} else {
		message = "DDL operation completed successfully"
	}

	return models.DbResponse{
		Success:  true,
		Message:  message,
		Affected: &affected,
	}
}

func (h *Handler) buildPayloadPreview(meta SQLMeta, params []interface{}) map[string]interface{} {
	if !h.cfg.LogPayloadPreview || len(params) == 0 {
		return nil
	}
	maxFields := h.cfg.PayloadPreviewMaxFields
	if maxFields <= 0 || maxFields > len(params) {
		maxFields = len(params)
	}
	if maxFields == 0 {
		return nil
	}

	preview := make(map[string]interface{}, maxFields)
	for i := 0; i < maxFields; i++ {
		key := fmt.Sprintf("param_%d", i+1)
		if i < len(meta.Cols) && meta.Cols[i] != "" {
			key = meta.Cols[i]
		}
		preview[key] = sanitizePreviewValue(params[i])
	}
	return preview
}

func (h *Handler) ensureRequestID(r *http.Request) string {
	headerName := strings.TrimSpace(h.cfg.RequestIDHeader)
	if headerName != "" {
		if val := strings.TrimSpace(r.Header.Get(headerName)); val != "" {
			return val
		}
	}
	id := generateRequestID()
	if headerName != "" {
		r.Header.Set(headerName, id)
	}
	return id
}

func (h *Handler) setRequestIDHeader(w http.ResponseWriter, requestID string) {
	if h.cfg.RequestIDHeader == "" || requestID == "" {
		return
	}
	w.Header().Set(h.cfg.RequestIDHeader, requestID)
}

func firstTable(meta SQLMeta) string {
	if len(meta.Tables) > 0 {
		return meta.Tables[0]
	}
	return ""
}

func opOrDefault(parsed string, isSelect bool) string {
	if parsed != "" {
		return parsed
	}
	if isSelect {
		return "SELECT"
	}
	return "UNKNOWN"
}

func valueOrZero(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func valueOrZeroInt(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func hashSQL(sql string) string {
	if sql == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(normalizeSQL(sql)))
	return hex.EncodeToString(sum[:])
}

func generateRequestID() string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err == nil {
		return hex.EncodeToString(buf)
	}
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

func sanitizePreviewValue(v interface{}) interface{} {
	switch val := v.(type) {
	case string:
		const maxLen = 256
		if len(val) > maxLen {
			return val[:maxLen] + "..."
		}
		return val
	default:
		return val
	}
}

func (h *Handler) handleInit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/init_method_not_allowed", "method", r.Method, "remote", r.RemoteAddr, "key_id", ai.KeyID)
		}
		return
	}

	// initialization modifies schema/data; apply same write authorization rules
	if h.cfg.ReadOnly {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		json.NewEncoder(w).Encode(models.InitResponse{Success: false, Error: "Initialization disabled (READ_ONLY=true)"})
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/init_forbidden_readonly", "remote", r.RemoteAddr, "key_id", ai.KeyID)
		}
		return
	}
	providedKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if h.cfg.APIKeyWrite != "" && providedKey != h.cfg.APIKeyWrite {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		json.NewEncoder(w).Encode(models.InitResponse{Success: false, Error: "Initialization requires write key"})
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/init_forbidden_wrong_key", "remote", r.RemoteAddr, "key_id", ai.KeyID)
		}
		return
	}

	// Limit request body size to prevent memory exhaustion
	r.Body = http.MaxBytesReader(w, r.Body, h.maxRequestBodySize)

	var req models.InitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		if logging.RequestLoggingEnabled() {
			ai := security.GetAuthInfo(r.Context())
			logging.Warnw("/init_invalid_json", "remote", r.RemoteAddr, "error", err, "key_id", ai.KeyID)
		}
		return
	}

	ctx, cancel := db.WithTimeout(r.Context())
	defer cancel()

	resp := h.executeInit(ctx, req)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
	if logging.RequestLoggingEnabled() {
		ops := 0
		if resp.OperationsPerformed != nil {
			ops = len(resp.OperationsPerformed)
		}
		ai := security.GetAuthInfo(r.Context())
		logging.Infow("/init",
			"success", resp.Success,
			"ops", ops,
			"duration_ms", resp.ExecutionTimeMs,
			"remote", r.RemoteAddr,
			"ua", r.UserAgent(),
			"key_id", ai.KeyID,
			"key_type", ai.KeyType,
		)
	}
}

func (h *Handler) executeInit(ctx context.Context, req models.InitRequest) models.InitResponse {
	start := time.Now()
	var operations []string

	tx, err := db.BeginTx(ctx)
	if err != nil {
		return models.InitResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to begin transaction: %v", err),
		}
	}
	defer tx.Rollback() // 如果没有commit，会自动rollback

	if req.InitType == "schema" || req.InitType == "full" {
		if req.SchemaSQL != "" {
			if _, err := tx.ExecContext(ctx, req.SchemaSQL); err != nil {
				return models.InitResponse{
					Success: false,
					Error:   fmt.Sprintf("Schema creation failed: %v", err),
				}
			}
			operations = append(operations, "Schema creation")
		}
	}

	if req.InitType == "data" || req.InitType == "full" {
		if req.DataSQL != "" {
			if _, err := tx.ExecContext(ctx, req.DataSQL); err != nil {
				return models.InitResponse{
					Success: false,
					Error:   fmt.Sprintf("Data initialization failed: %v", err),
				}
			}
			operations = append(operations, "Data initialization")
		}
	}

	if err := tx.Commit(); err != nil {
		return models.InitResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to commit transaction: %v", err),
		}
	}

	duration := time.Since(start)
	return models.InitResponse{
		Success:             true,
		OperationsPerformed: operations,
		ExecutionTimeMs:     duration.Milliseconds(),
	}
}

func (h *Handler) handleMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx, cancel := db.WithTimeout(r.Context())
	defer cancel()

	stats, err := db.GetTableStats(ctx)
	if err != nil {
		logging.Errorw("meta_handler_error", "error", err)
		http.Error(w, "Failed to retrieve metadata", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"tables":  stats,
	})

	if logging.RequestLoggingEnabled() {
		ai := security.GetAuthInfo(r.Context())
		logging.Infow("/meta/tables",
			"count", len(stats),
			"remote", r.RemoteAddr,
			"key_id", ai.KeyID,
		)
	}
}
