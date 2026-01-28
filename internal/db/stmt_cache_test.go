package db

import (
	"errors"
	"testing"
)

func TestHashQuery(t *testing.T) {
	// Same query should produce same hash
	hash1 := hashQuery("SELECT * FROM users")
	hash2 := hashQuery("SELECT * FROM users")
	if hash1 != hash2 {
		t.Error("same query should produce same hash")
	}

	// Different query should produce different hash
	hash3 := hashQuery("SELECT * FROM products")
	if hash1 == hash3 {
		t.Error("different query should produce different hash")
	}

	// Empty query
	hash4 := hashQuery("")
	if hash4 == "" {
		t.Error("empty query should still produce a hash")
	}
}

func TestIsConnectionError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "connection reset by peer",
			err:  errors.New("connection reset by peer"),
			want: true,
		},
		{
			name: "broken pipe",
			err:  errors.New("write: broken pipe"),
			want: true,
		},
		{
			name: "eof",
			err:  errors.New("unexpected EOF"),
			want: true,
		},
		{
			name: "connection closed",
			err:  errors.New("connection closed"),
			want: true,
		},
		{
			name: "bad connection",
			err:  errors.New("driver: bad connection"),
			want: true,
		},
		{
			name: "invalid connection",
			err:  errors.New("invalid connection"),
			want: true,
		},
		{
			name: "syntax error",
			err:  errors.New("syntax error in SQL"),
			want: false,
		},
		{
			name: "table not found",
			err:  errors.New("table 'users' not found"),
			want: false,
		},
		{
			name: "constraint violation",
			err:  errors.New("unique constraint violation"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isConnectionError(tt.err)
			if got != tt.want {
				t.Errorf("isConnectionError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestPreparedStmtCache_Stats_Disabled(t *testing.T) {
	cache := &PreparedStmtCache{enabled: false}
	stats := cache.Stats()

	if enabled, ok := stats["enabled"].(bool); !ok || enabled {
		t.Error("expected enabled=false for disabled cache")
	}
}

func TestPreparedStmtCache_Clear_Disabled(t *testing.T) {
	cache := &PreparedStmtCache{enabled: false}
	// Should not panic
	cache.Clear()
}

func TestGetStmtCacheStats_Nil(t *testing.T) {
	oldCache := stmtCache
	stmtCache = nil
	defer func() { stmtCache = oldCache }()

	stats := GetStmtCacheStats()
	if enabled, ok := stats["enabled"].(bool); !ok || enabled {
		t.Error("expected enabled=false when cache is nil")
	}
}

func TestClearStmtCache_Nil(t *testing.T) {
	oldCache := stmtCache
	stmtCache = nil
	defer func() { stmtCache = oldCache }()

	// Should not panic
	ClearStmtCache()
}

func TestInitStmtCache_Disabled(t *testing.T) {
	oldCache := stmtCache
	defer func() { stmtCache = oldCache }()

	InitStmtCache(false, 100)
	if stmtCache.enabled {
		t.Error("expected cache to be disabled when enabled=false")
	}

	InitStmtCache(true, 0)
	if stmtCache.enabled {
		t.Error("expected cache to be disabled when capacity=0")
	}

	InitStmtCache(true, -1)
	if stmtCache.enabled {
		t.Error("expected cache to be disabled when capacity<0")
	}
}

func TestInitStmtCache_Enabled(t *testing.T) {
	oldCache := stmtCache
	defer func() { stmtCache = oldCache }()

	InitStmtCache(true, 100)
	if !stmtCache.enabled {
		t.Error("expected cache to be enabled")
	}
	if stmtCache.capacity != 100 {
		t.Errorf("expected capacity=100, got %d", stmtCache.capacity)
	}
}
