package config

import (
	"os"
	"strings"
	"testing"
)

func TestConfig_Validate_Success(t *testing.T) {
	cfg := Config{
		Port:                  "8080",
		MaxOpenConns:          10,
		MaxIdleConns:          5,
		QueryTimeoutMs:        30000,
		MaxConcurrentRequests: 100,
		MaxRequestBodySize:    1048576,
		MaxCacheEntryRows:     500,
	}

	if err := cfg.Validate(); err != nil {
		t.Errorf("expected valid config, got error: %v", err)
	}
}

func TestConfig_Validate_MaxIdleConnsExceedsMaxOpenConns(t *testing.T) {
	cfg := Config{
		Port:                  "8080",
		MaxOpenConns:          5,
		MaxIdleConns:          10, // exceeds MaxOpenConns
		QueryTimeoutMs:        30000,
		MaxConcurrentRequests: 100,
		MaxRequestBodySize:    1048576,
		MaxCacheEntryRows:     500,
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected validation error for MaxIdleConns > MaxOpenConns")
	}
	if !strings.Contains(err.Error(), "MaxIdleConns") {
		t.Errorf("error should mention MaxIdleConns, got: %v", err)
	}
}

func TestConfig_Validate_InvalidQueryTimeout(t *testing.T) {
	cfg := Config{
		Port:                  "8080",
		MaxOpenConns:          10,
		MaxIdleConns:          5,
		QueryTimeoutMs:        0, // invalid
		MaxConcurrentRequests: 100,
		MaxRequestBodySize:    1048576,
		MaxCacheEntryRows:     500,
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected validation error for QueryTimeoutMs <= 0")
	}
	if !strings.Contains(err.Error(), "QueryTimeoutMs") {
		t.Errorf("error should mention QueryTimeoutMs, got: %v", err)
	}
}

func TestConfig_Validate_InvalidPort(t *testing.T) {
	tests := []struct {
		name string
		port string
	}{
		{"empty", ""},
		{"non-numeric", "abc"},
		{"zero", "0"},
		{"too large", "99999"},
		{"negative", "-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{
				Port:                  tt.port,
				MaxOpenConns:          10,
				MaxIdleConns:          5,
				QueryTimeoutMs:        30000,
				MaxConcurrentRequests: 100,
				MaxRequestBodySize:    1048576,
				MaxCacheEntryRows:     500,
			}

			err := cfg.Validate()
			if err == nil {
				t.Errorf("expected validation error for port=%q", tt.port)
			}
		})
	}
}

func TestConfig_Validate_NegativeMaxConcurrentRequests(t *testing.T) {
	cfg := Config{
		Port:                  "8080",
		MaxOpenConns:          10,
		MaxIdleConns:          5,
		QueryTimeoutMs:        30000,
		MaxConcurrentRequests: -1, // invalid
		MaxRequestBodySize:    1048576,
		MaxCacheEntryRows:     500,
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected validation error for negative MaxConcurrentRequests")
	}
}

func TestConfig_Validate_CacheTTLWhenEnabled(t *testing.T) {
	cfg := Config{
		Port:                  "8080",
		MaxOpenConns:          10,
		MaxIdleConns:          5,
		QueryTimeoutMs:        30000,
		MaxConcurrentRequests: 100,
		EnableResultCache:     true,
		ResultCacheTTL:        0, // invalid when cache enabled
		MaxRequestBodySize:    1048576,
		MaxCacheEntryRows:     500,
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected validation error for ResultCacheTTL <= 0 when cache enabled")
	}
}

func TestConfig_Validate_CacheTTLWhenDisabled(t *testing.T) {
	cfg := Config{
		Port:                  "8080",
		MaxOpenConns:          10,
		MaxIdleConns:          5,
		QueryTimeoutMs:        30000,
		MaxConcurrentRequests: 100,
		EnableResultCache:     false,
		ResultCacheTTL:        0, // OK when cache disabled
		MaxRequestBodySize:    1048576,
		MaxCacheEntryRows:     500,
	}

	err := cfg.Validate()
	if err != nil {
		t.Errorf("expected no error when cache disabled, got: %v", err)
	}
}

func TestConfig_Validate_InvalidRequestBodySize(t *testing.T) {
	cfg := Config{
		Port:                  "8080",
		MaxOpenConns:          10,
		MaxIdleConns:          5,
		QueryTimeoutMs:        30000,
		MaxConcurrentRequests: 100,
		MaxRequestBodySize:    0, // invalid
		MaxCacheEntryRows:     500,
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected validation error for MaxRequestBodySize <= 0")
	}
}

func TestConfig_Validate_InvalidMaxCacheEntryRows(t *testing.T) {
	cfg := Config{
		Port:                  "8080",
		MaxOpenConns:          10,
		MaxIdleConns:          5,
		QueryTimeoutMs:        30000,
		MaxConcurrentRequests: 100,
		MaxRequestBodySize:    1048576,
		MaxCacheEntryRows:     0, // invalid
	}

	err := cfg.Validate()
	if err == nil {
		t.Error("expected validation error for MaxCacheEntryRows <= 0")
	}
}

func TestConfig_ValidateWithWarnings_DefaultAPIKey(t *testing.T) {
	cfg := Config{
		APIKey: "change-me",
	}

	warnings := cfg.ValidateWithWarnings()
	if len(warnings) == 0 {
		t.Error("expected warning for default API key")
	}

	found := false
	for _, w := range warnings {
		if strings.Contains(w, "change-me") {
			found = true
			break
		}
	}
	if !found {
		t.Error("warning should mention 'change-me'")
	}
}

func TestConfig_ValidateWithWarnings_CustomAPIKey(t *testing.T) {
	cfg := Config{
		APIKey: "my-secure-key",
	}

	warnings := cfg.ValidateWithWarnings()
	if len(warnings) != 0 {
		t.Errorf("expected no warnings for custom API key, got: %v", warnings)
	}
}

func TestConfig_BuildDSN_FromEnv(t *testing.T) {
	cfg := Config{
		DSN:    "",
		DMHost: "localhost",
		DMPort: "5237",
		DMUser: "SYSDBA",
		DMPass: "SYSDBA",
		DMDB:   "DAMENG",
	}

	dsn := cfg.BuildDSN()
	if !strings.Contains(dsn, "localhost:5237") {
		t.Errorf("DSN should contain host:port, got: %s", dsn)
	}
	if !strings.Contains(dsn, "SYSDBA:SYSDBA") {
		t.Errorf("DSN should contain user:pass, got: %s", dsn)
	}
	if !strings.HasPrefix(dsn, "dm://") {
		t.Errorf("DSN should start with dm://, got: %s", dsn)
	}
}

func TestConfig_BuildDSN_FromDSN(t *testing.T) {
	customDSN := "dm://user:pass@host:1234?param=value"
	cfg := Config{
		DSN:    customDSN,
		DMHost: "localhost", // should be ignored
		DMPort: "5237",
		DMUser: "SYSDBA",
		DMPass: "SYSDBA",
	}

	dsn := cfg.BuildDSN()
	if dsn != customDSN {
		t.Errorf("expected DSN=%q, got %q", customDSN, dsn)
	}
}

func TestLoad_Defaults(t *testing.T) {
	// Clear any existing env vars that might affect the test
	envVars := []string{
		"DM_API_KEY", "PORT", "HOST", "DB_MAX_OPEN", "DB_MAX_IDLE",
		"DB_QUERY_TIMEOUT_MS", "MAX_CONCURRENT_REQUESTS",
	}
	savedVars := make(map[string]string)
	for _, v := range envVars {
		savedVars[v] = os.Getenv(v)
		os.Unsetenv(v)
	}
	defer func() {
		for k, v := range savedVars {
			if v != "" {
				os.Setenv(k, v)
			}
		}
	}()

	cfg := Load()

	// Check defaults
	if cfg.APIKey != "change-me" {
		t.Errorf("expected default APIKey='change-me', got %q", cfg.APIKey)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected default Port='8080', got %q", cfg.Port)
	}
	if cfg.Host != "0.0.0.0" {
		t.Errorf("expected default Host='0.0.0.0', got %q", cfg.Host)
	}
	if cfg.MaxOpenConns != 10 {
		t.Errorf("expected default MaxOpenConns=10, got %d", cfg.MaxOpenConns)
	}
}

func TestLoad_FromEnv(t *testing.T) {
	os.Setenv("DM_API_KEY", "test-key")
	os.Setenv("PORT", "9000")
	defer func() {
		os.Unsetenv("DM_API_KEY")
		os.Unsetenv("PORT")
	}()

	cfg := Load()

	if cfg.APIKey != "test-key" {
		t.Errorf("expected APIKey='test-key', got %q", cfg.APIKey)
	}
	if cfg.Port != "9000" {
		t.Errorf("expected Port='9000', got %q", cfg.Port)
	}
}

func TestAtoiDefault(t *testing.T) {
	tests := []struct {
		s    string
		def  int
		want int
	}{
		{"10", 5, 10},
		{"", 5, 5},
		{"abc", 5, 5},
		{"-1", 5, -1},
		{"0", 5, 0},
	}

	for _, tt := range tests {
		got := atoiDefault(tt.s, tt.def)
		if got != tt.want {
			t.Errorf("atoiDefault(%q, %d) = %d, want %d", tt.s, tt.def, got, tt.want)
		}
	}
}

func TestAtobDefault(t *testing.T) {
	tests := []struct {
		s    string
		def  bool
		want bool
	}{
		{"true", false, true},
		{"TRUE", false, true},
		{"True", false, true},
		{"1", false, true},
		{"t", false, true},
		{"yes", false, true},
		{"y", false, true},
		{"false", true, false},
		{"FALSE", true, false},
		{"0", true, false},
		{"f", true, false},
		{"no", true, false},
		{"n", true, false},
		{"", true, true},
		{"invalid", false, false},
	}

	for _, tt := range tests {
		got := atobDefault(tt.s, tt.def)
		if got != tt.want {
			t.Errorf("atobDefault(%q, %v) = %v, want %v", tt.s, tt.def, got, tt.want)
		}
	}
}

func TestAtoi64Default(t *testing.T) {
	tests := []struct {
		s    string
		def  int64
		want int64
	}{
		{"1048576", 0, 1048576},
		{"", 1000, 1000},
		{"abc", 1000, 1000},
		{"-1", 1000, -1},
		{"9223372036854775807", 0, 9223372036854775807}, // max int64
	}

	for _, tt := range tests {
		got := atoi64Default(tt.s, tt.def)
		if got != tt.want {
			t.Errorf("atoi64Default(%q, %d) = %d, want %d", tt.s, tt.def, got, tt.want)
		}
	}
}
