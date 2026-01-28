package models

// DbRequest 统一数据库操作请求
type DbRequest struct {
	SQL     string        `json:"sql"`
	Params  []interface{} `json:"params,omitempty"`
	Options *DbOptions    `json:"options,omitempty"`
}

// DbOptions 数据库操作选项
type DbOptions struct {
	TimeoutMs int `json:"timeout_ms,omitempty"`
	Limit     int `json:"limit,omitempty"`
}

// DbResponse 统一数据库操作响应 - 专为Rust设计
type DbResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`

	// 查询结果（SELECT时返回）
	Data  []map[string]interface{} `json:"data,omitempty"`
	Count *int                     `json:"count,omitempty"`

	// 操作结果（INSERT/UPDATE/DELETE时返回）
	Affected *int64 `json:"affected,omitempty"`

	// 错误信息（失败时返回）
	ErrorCode   string `json:"error_code,omitempty"`
	ErrorDetail string `json:"error_detail,omitempty"`
}

// InitRequest 数据库初始化请求
type InitRequest struct {
	InitType      string `json:"init_type"`      // "schema" | "data" | "full"
	SchemaSQL     string `json:"schema_sql,omitempty"`
	DataSQL       string `json:"data_sql,omitempty"`
	DropExisting  bool   `json:"drop_existing,omitempty"`
}

// InitResponse 数据库初始化响应
type InitResponse struct {
	Success              bool     `json:"success"`
	OperationsPerformed  []string `json:"operations_performed"`
	ExecutionTimeMs      int64    `json:"execution_time_ms"`
	Error                string   `json:"error,omitempty"`
}

// HealthResponse 健康检查响应
type HealthResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}
