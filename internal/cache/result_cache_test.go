package cache

import (
	"sync"
	"testing"
	"time"

	"dm-gateway/internal/models"
)

// resetGlobalCache clears the global cache for testing
func resetGlobalCache() {
	globalCache = nil
	globalMaxEntryRows = 0
	once = sync.Once{}
}

func TestResultCache_GetSet(t *testing.T) {
	resetGlobalCache()
	Init(100, 60)

	sql := "SELECT * FROM users"
	params := []interface{}{1, "test"}
	count := 5
	resp := models.DbResponse{
		Success: true,
		Message: "OK",
		Count:   &count,
		Data:    []map[string]interface{}{{"id": 1}},
	}

	// Should miss initially
	_, ok := Get(sql, params, nil)
	if ok {
		t.Error("expected cache miss on empty cache")
	}

	// Set and get
	Set(sql, params, nil, resp)
	got, ok := Get(sql, params, nil)
	if !ok {
		t.Error("expected cache hit after set")
	}
	if got.Message != resp.Message {
		t.Errorf("got message %q, want %q", got.Message, resp.Message)
	}
}

func TestResultCache_TTLExpiry(t *testing.T) {
	resetGlobalCache()
	Init(100, 1) // 1 second TTL

	sql := "SELECT * FROM users"
	count := 1
	resp := models.DbResponse{Success: true, Count: &count}

	Set(sql, nil, nil, resp)

	// Should hit immediately
	_, ok := Get(sql, nil, nil)
	if !ok {
		t.Error("expected cache hit before expiry")
	}

	// Wait for TTL
	time.Sleep(1100 * time.Millisecond)

	// Should miss after expiry
	_, ok = Get(sql, nil, nil)
	if ok {
		t.Error("expected cache miss after TTL expiry")
	}
}

func TestResultCache_LRUEviction(t *testing.T) {
	resetGlobalCache()
	Init(3, 60) // capacity 3

	count := 1
	resp := models.DbResponse{Success: true, Count: &count}

	// Fill cache
	Set("SELECT 1", nil, nil, resp)
	Set("SELECT 2", nil, nil, resp)
	Set("SELECT 3", nil, nil, resp)

	// All should hit
	if _, ok := Get("SELECT 1", nil, nil); !ok {
		t.Error("expected hit for SELECT 1")
	}
	if _, ok := Get("SELECT 2", nil, nil); !ok {
		t.Error("expected hit for SELECT 2")
	}
	if _, ok := Get("SELECT 3", nil, nil); !ok {
		t.Error("expected hit for SELECT 3")
	}

	// Add one more, should evict oldest (SELECT 1 was accessed, so SELECT 2 might be evicted)
	// Actually after GET of SELECT 1, the order is: SELECT 1 (front), SELECT 3, SELECT 2 (back)
	// After GET of SELECT 2, order is: SELECT 2, SELECT 1, SELECT 3 (back)
	// After GET of SELECT 3, order is: SELECT 3, SELECT 2, SELECT 1 (back)
	Set("SELECT 4", nil, nil, resp)

	// SELECT 1 should be evicted (was at back)
	if _, ok := Get("SELECT 1", nil, nil); ok {
		t.Error("expected SELECT 1 to be evicted")
	}

	// Others should still be there
	if _, ok := Get("SELECT 2", nil, nil); !ok {
		t.Error("expected hit for SELECT 2")
	}
	if _, ok := Get("SELECT 3", nil, nil); !ok {
		t.Error("expected hit for SELECT 3")
	}
	if _, ok := Get("SELECT 4", nil, nil); !ok {
		t.Error("expected hit for SELECT 4")
	}
}

func TestResultCache_MaxEntryRows(t *testing.T) {
	resetGlobalCache()
	SetMaxEntryRows(10)
	Init(100, 60)

	// Small result - should be cached
	smallCount := 5
	smallResp := models.DbResponse{Success: true, Count: &smallCount}
	Set("SELECT small", nil, nil, smallResp)

	if _, ok := Get("SELECT small", nil, nil); !ok {
		t.Error("expected small result to be cached")
	}

	// Large result - should NOT be cached
	largeCount := 100
	largeResp := models.DbResponse{Success: true, Count: &largeCount}
	Set("SELECT large", nil, nil, largeResp)

	if _, ok := Get("SELECT large", nil, nil); ok {
		t.Error("expected large result to NOT be cached")
	}
}

func TestResultCache_ShouldCache(t *testing.T) {
	tests := []struct {
		name    string
		count   *int
		maxRows int
		want    bool
	}{
		{
			name:    "nil count",
			count:   nil,
			maxRows: 100,
			want:    true,
		},
		{
			name:    "within limit",
			count:   intPtr(50),
			maxRows: 100,
			want:    true,
		},
		{
			name:    "at limit",
			count:   intPtr(100),
			maxRows: 100,
			want:    true,
		},
		{
			name:    "over limit",
			count:   intPtr(101),
			maxRows: 100,
			want:    false,
		},
		{
			name:    "no limit configured",
			count:   intPtr(1000),
			maxRows: 0,
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := models.DbResponse{Count: tt.count}
			got := ShouldCache(resp, tt.maxRows)
			if got != tt.want {
				t.Errorf("ShouldCache() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResultCache_ConcurrentAccess(t *testing.T) {
	resetGlobalCache()
	Init(100, 60)

	count := 1
	resp := models.DbResponse{Success: true, Count: &count}

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(2)
		sql := "SELECT " + string(rune('A'+i%26))

		go func(s string) {
			defer wg.Done()
			Set(s, nil, nil, resp)
		}(sql)

		go func(s string) {
			defer wg.Done()
			Get(s, nil, nil)
		}(sql)
	}
	wg.Wait()

	// If we got here without deadlock or panic, test passes
}

func TestResultCache_Stats(t *testing.T) {
	resetGlobalCache()
	Init(100, 60)

	count := 1
	resp := models.DbResponse{Success: true, Count: &count}

	// Generate some hits and misses
	Set("SELECT 1", nil, nil, resp)
	Get("SELECT 1", nil, nil) // hit
	Get("SELECT 2", nil, nil) // miss

	stats := Stats()

	if enabled, ok := stats["enabled"].(bool); !ok || !enabled {
		t.Error("expected enabled=true in stats")
	}
	if hits, ok := stats["hits"].(int64); !ok || hits != 1 {
		t.Errorf("expected hits=1, got %v", stats["hits"])
	}
	if misses, ok := stats["misses"].(int64); !ok || misses != 1 {
		t.Errorf("expected misses=1, got %v", stats["misses"])
	}
}

func TestResultCache_GenerateKey(t *testing.T) {
	// Same SQL with same params should generate same key
	key1 := GenerateKey("SELECT * FROM users", []interface{}{1}, nil)
	key2 := GenerateKey("SELECT * FROM users", []interface{}{1}, nil)
	if key1 != key2 {
		t.Error("same input should generate same key")
	}

	// Different params should generate different key
	key3 := GenerateKey("SELECT * FROM users", []interface{}{2}, nil)
	if key1 == key3 {
		t.Error("different params should generate different key")
	}

	// Different options should generate different key
	key4 := GenerateKey("SELECT * FROM users", []interface{}{1}, &models.DbOptions{Limit: 10})
	if key1 == key4 {
		t.Error("different options should generate different key")
	}
}

func TestResultCache_NotInitialized(t *testing.T) {
	resetGlobalCache()
	// Don't call Init

	count := 1
	resp := models.DbResponse{Success: true, Count: &count}

	// Should not panic
	Set("SELECT 1", nil, nil, resp)
	_, ok := Get("SELECT 1", nil, nil)
	if ok {
		t.Error("expected miss when cache not initialized")
	}

	stats := Stats()
	if enabled, ok := stats["enabled"].(bool); ok && enabled {
		t.Error("expected enabled=false when not initialized")
	}
}

func intPtr(i int) *int {
	return &i
}
