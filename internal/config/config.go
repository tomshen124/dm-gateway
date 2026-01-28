package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	APIKey      string
	APIKeyWrite string

	DSN    string
	DMHost string
	DMPort string
	DMUser string
	DMPass string
	DMDB   string

	Host string
	Port string

	MaxOpenConns          int
	MaxIdleConns          int
	ConnMaxLifetimeMs     int
	QueryTimeoutMs        int
	MaxConcurrentRequests int
	MaxResultRows         int

	// Prepared Statement Cache
	EnableStmtCache bool
	StmtCacheSize   int

	// Result Cache
	EnableResultCache      bool
	ResultCacheTTL         int // seconds
	ResultCacheMaxEntries  int
	MaxCacheEntryRows      int // max rows to cache per entry (memory protection)

	// Logging
	LogLevel       string // debug|info|warn|error
	LogFormat      string // text|json
	LogSlowQueryMs int
	RequestLog     bool
	LogToFile      bool   // whether to write logs to file (in addition to stdout)
	LogDir         string // directory for log files
	LogMaxDays     int    // days to keep old log files (0 = keep forever)

	// Dev/ops toggles
	AllowStartWithoutDB bool // when true, service starts even if Ping fails

	// Access control
	AllowedIPs string // CSV of CIDR or IPs
	TrustProxy bool   // whether to trust X-Forwarded-For for client IP
	ReadOnly   bool   // if true, only allow SELECT unless write key provided

	// Request limits
	MaxRequestBodySize int64 // max request body size in bytes (default 1MB)

	// Request tracing & auditing
	RequestIDHeader         string
	LogPayloadPreview       bool
	PayloadPreviewMaxFields int
	OperationLogBufferSize  int
	OperationLogToDB        bool
	OperationLogBatchSize   int
	OperationLogFlushMs     int
	OperationLogWorkers     int
	OperationLogChanSize    int
	OperationLogSQLStats    bool

	// Pool tuning
	AutoTunePool bool // when true, automatically size DB pool based on CPU cores
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func Load() Config {
	cfg := Config{
		APIKey:                  getenv("DM_API_KEY", "change-me"),
		APIKeyWrite:             getenv("DM_API_KEY_WRITE", ""),
		DSN:                     getenv("DM_DSN", ""),
		DMHost:                  getenv("DM_HOST", "127.0.0.1"),
		DMPort:                  getenv("DM_PORT", "5237"),
		DMUser:                  getenv("DM_USER", "SYSDBA"),
		DMPass:                  getenv("DM_PASSWORD", "SYSDBA"),
		DMDB:                    getenv("DM_DATABASE", "DAMENG"),
		Host:                    getenv("HOST", "0.0.0.0"),
		Port:                    getenv("PORT", "8080"),
		MaxOpenConns:            atoiDefault(getenv("DB_MAX_OPEN", "10"), 10),
		MaxIdleConns:            atoiDefault(getenv("DB_MAX_IDLE", "2"), 2),
		ConnMaxLifetimeMs:       atoiDefault(getenv("DB_CONN_LIFETIME_MS", "300000"), 300000),
		QueryTimeoutMs:          atoiDefault(getenv("DB_QUERY_TIMEOUT_MS", "30000"), 30000),
		MaxConcurrentRequests:   atoiDefault(getenv("MAX_CONCURRENT_REQUESTS", "100"), 100),
		MaxResultRows:           atoiDefault(getenv("MAX_RESULT_ROWS", "1000"), 1000),
		EnableStmtCache:         atobDefault(getenv("ENABLE_STMT_CACHE", "true"), true),
		StmtCacheSize:           atoiDefault(getenv("STMT_CACHE_SIZE", "100"), 100),
		EnableResultCache:       atobDefault(getenv("ENABLE_RESULT_CACHE", "false"), false),
		ResultCacheTTL:          atoiDefault(getenv("RESULT_CACHE_TTL", "60"), 60),
		ResultCacheMaxEntries:   atoiDefault(getenv("RESULT_CACHE_MAX_ENTRIES", "1000"), 1000),
		MaxCacheEntryRows:       atoiDefault(getenv("MAX_CACHE_ENTRY_ROWS", "500"), 500),
		LogLevel:                strings.ToLower(getenv("LOG_LEVEL", "info")),
		LogFormat:               strings.ToLower(getenv("LOG_FORMAT", "text")),
		LogSlowQueryMs:          atoiDefault(getenv("LOG_SLOW_QUERY_MS", "500"), 500),
		RequestLog:              atobDefault(getenv("REQUEST_LOG", "true"), true),
		LogToFile:               atobDefault(getenv("LOG_TO_FILE", "false"), false),
		LogDir:                  getenv("LOG_DIR", "./logs"),
		LogMaxDays:              atoiDefault(getenv("LOG_MAX_DAYS", "30"), 30),
		AllowStartWithoutDB:     atobDefault(getenv("ALLOW_START_WITHOUT_DB", "false"), false),
		AllowedIPs:              getenv("ALLOWED_IPS", ""),
		TrustProxy:              atobDefault(getenv("TRUST_PROXY", "false"), false),
		ReadOnly:                atobDefault(getenv("READ_ONLY", "true"), true),
		MaxRequestBodySize:      atoi64Default(getenv("MAX_REQUEST_BODY_SIZE", "1048576"), 1048576), // 1MB default
		RequestIDHeader:         getenv("REQUEST_ID_HEADER", "X-Request-ID"),
		LogPayloadPreview:       atobDefault(getenv("LOG_PAYLOAD_PREVIEW", "false"), false),
		PayloadPreviewMaxFields: atoiDefault(getenv("PAYLOAD_PREVIEW_MAX_FIELDS", "5"), 5),
		OperationLogBufferSize:  atoiDefault(getenv("OPERATION_LOG_BUFFER_SIZE", "0"), 0),
		OperationLogToDB:        atobDefault(getenv("OPERATION_LOG_TO_DB", "false"), false),
		OperationLogBatchSize:   atoiDefault(getenv("OPERATION_LOG_BATCH_SIZE", "100"), 100),
		OperationLogFlushMs:     atoiDefault(getenv("OPERATION_LOG_FLUSH_MS", "5000"), 5000),
		OperationLogWorkers:     atoiDefault(getenv("OPERATION_LOG_WORKERS", "2"), 2),
		OperationLogChanSize:    atoiDefault(getenv("OPERATION_LOG_CHAN_SIZE", "10000"), 10000),
		OperationLogSQLStats:    atobDefault(getenv("OPERATION_LOG_SQL_STATS", "false"), false),
		AutoTunePool:            atobDefault(getenv("DB_POOL_AUTO", "false"), false),
	}
	return cfg
}

func (c Config) BuildDSN() string {
	if c.DSN != "" {
		return c.DSN
	}
	// dm://user:password@host:port?autoCommit=true
	return fmt.Sprintf("dm://%s:%s@%s:%s?autoCommit=true", c.DMUser, c.DMPass, c.DMHost, c.DMPort)
}

func atoiDefault(s string, def int) int {
	var v int
	_, err := fmt.Sscanf(s, "%d", &v)
	if err != nil {
		return def
	}
	return v
}

func atobDefault(s string, def bool) bool {
	ls := strings.ToLower(strings.TrimSpace(s))
	switch ls {
	case "1", "t", "true", "yes", "y":
		return true
	case "0", "f", "false", "no", "n":
		return false
	default:
		return def
	}
}

func atoi64Default(s string, def int64) int64 {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return def
	}
	return v
}

// Validate checks configuration values for consistency and validity.
// Returns an error if critical validation fails, or nil with warnings logged.
func (c Config) Validate() error {
	var errs []string

	// MaxOpenConns should be >= MaxIdleConns
	if c.MaxOpenConns > 0 && c.MaxIdleConns > c.MaxOpenConns {
		errs = append(errs, fmt.Sprintf("MaxIdleConns (%d) must not exceed MaxOpenConns (%d)", c.MaxIdleConns, c.MaxOpenConns))
	}

	// QueryTimeoutMs must be positive
	if c.QueryTimeoutMs <= 0 {
		errs = append(errs, "QueryTimeoutMs must be > 0")
	}

	// Port validation
	port, err := strconv.Atoi(c.Port)
	if err != nil || port < 1 || port > 65535 {
		errs = append(errs, fmt.Sprintf("Port must be a valid port number (1-65535), got: %s", c.Port))
	}

	// MaxConcurrentRequests must be non-negative
	if c.MaxConcurrentRequests < 0 {
		errs = append(errs, "MaxConcurrentRequests must be >= 0")
	}

	// ResultCacheTTL must be positive when cache is enabled
	if c.EnableResultCache && c.ResultCacheTTL <= 0 {
		errs = append(errs, "ResultCacheTTL must be > 0 when cache is enabled")
	}

	// MaxRequestBodySize must be positive
	if c.MaxRequestBodySize <= 0 {
		errs = append(errs, "MaxRequestBodySize must be > 0")
	}

	// MaxCacheEntryRows must be positive
	if c.MaxCacheEntryRows <= 0 {
		errs = append(errs, "MaxCacheEntryRows must be > 0")
	}

	if len(errs) > 0 {
		return errors.New("config validation failed: " + strings.Join(errs, "; "))
	}

	return nil
}

// ValidateWithWarnings performs validation and returns warnings that don't prevent startup.
func (c Config) ValidateWithWarnings() (warnings []string) {
	// Warn about default API key in production
	if c.APIKey == "change-me" {
		warnings = append(warnings, "Using default API key 'change-me' - please set DM_API_KEY in production")
	}

	return warnings
}
