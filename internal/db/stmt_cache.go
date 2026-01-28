package db

import (
	"container/list"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"dm-gateway/internal/logging"
)

// PreparedStmtCache implements an LRU cache for prepared statements
type PreparedStmtCache struct {
	capacity int
	enabled  bool
	mu       sync.Mutex
	cache    map[string]*cacheEntry
	lru      *list.List
	hits     int64
	misses   int64
}

type cacheEntry struct {
	key       string
	stmt      *sql.Stmt
	element   *list.Element
	createdAt time.Time
	lastUsed  time.Time
	useCount  int64
}

var stmtCache *PreparedStmtCache

// InitStmtCache initializes the prepared statement cache
func InitStmtCache(enabled bool, capacity int) {
	if !enabled || capacity <= 0 {
		stmtCache = &PreparedStmtCache{enabled: false}
		logging.Infow("stmt_cache_disabled")
		return
	}

	stmtCache = &PreparedStmtCache{
		enabled:  true,
		capacity: capacity,
		cache:    make(map[string]*cacheEntry, capacity),
		lru:      list.New(),
	}

	logging.Infow("stmt_cache_initialized", "capacity", capacity)
}

// getOrPrepare returns a prepared statement from cache or creates a new one
func (c *PreparedStmtCache) getOrPrepare(ctx context.Context, query string) (*sql.Stmt, error) {
	if !c.enabled || sqlDB == nil {
		return sqlDB.PrepareContext(ctx, query)
	}

	key := hashQuery(query)

	c.mu.Lock()
	defer c.mu.Unlock()

	// Check if statement exists in cache
	if entry, ok := c.cache[key]; ok {
		// Update LRU position
		c.lru.MoveToFront(entry.element)
		entry.lastUsed = time.Now()
		entry.useCount++
		c.hits++
		return entry.stmt, nil
	}

	// Cache miss - prepare new statement
	c.misses++

	stmt, err := sqlDB.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}

	// Evict oldest entry if cache is full
	if c.lru.Len() >= c.capacity {
		c.evictOldest()
	}

	// Add new entry to cache
	now := time.Now()
	entry := &cacheEntry{
		key:       key,
		stmt:      stmt,
		createdAt: now,
		lastUsed:  now,
		useCount:  1,
	}
	entry.element = c.lru.PushFront(entry)
	c.cache[key] = entry

	return stmt, nil
}

// evictOldest removes the least recently used statement from cache
func (c *PreparedStmtCache) evictOldest() {
	oldest := c.lru.Back()
	if oldest == nil {
		return
	}

	entry := oldest.Value.(*cacheEntry)
	c.lru.Remove(oldest)
	delete(c.cache, entry.key)

	// Close the prepared statement
	if err := entry.stmt.Close(); err != nil {
		logging.Warnw("stmt_cache_close_error", "error", err)
	}
}

// Clear removes all entries from the cache
func (c *PreparedStmtCache) Clear() {
	if !c.enabled {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	for _, entry := range c.cache {
		if err := entry.stmt.Close(); err != nil {
			logging.Warnw("stmt_cache_clear_error", "error", err)
		}
	}

	c.cache = make(map[string]*cacheEntry, c.capacity)
	c.lru = list.New()
	c.hits = 0
	c.misses = 0

	logging.Infow("stmt_cache_cleared")
}

// removeByKey removes a specific entry from cache by its key (thread-safe)
func (c *PreparedStmtCache) removeByKey(key string) {
	if !c.enabled {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if entry, ok := c.cache[key]; ok {
		c.lru.Remove(entry.element)
		delete(c.cache, entry.key)
		if err := entry.stmt.Close(); err != nil {
			logging.Warnw("stmt_cache_remove_error", "error", err)
		}
		logging.Infow("stmt_cache_entry_removed", "reason", "connection_error")
	}
}

// Stats returns cache statistics
func (c *PreparedStmtCache) Stats() map[string]interface{} {
	if !c.enabled {
		return map[string]interface{}{"enabled": false}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	total := c.hits + c.misses
	hitRate := 0.0
	if total > 0 {
		hitRate = float64(c.hits) / float64(total) * 100
	}

	return map[string]interface{}{
		"enabled":   true,
		"capacity":  c.capacity,
		"size":      len(c.cache),
		"hits":      c.hits,
		"misses":    c.misses,
		"hit_rate":  hitRate,
		"evictions": c.misses - int64(len(c.cache)),
	}
}

// hashQuery generates a hash for the SQL query
func hashQuery(query string) string {
	h := sha256.New()
	h.Write([]byte(query))
	return hex.EncodeToString(h.Sum(nil))
}

// QueryWithCache executes a query using cached prepared statement
func QueryWithCache(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if stmtCache == nil || !stmtCache.enabled {
		return Query(ctx, query, args...)
	}

	start := time.Now()
	key := hashQuery(query)
	stmt, err := stmtCache.getOrPrepare(ctx, query)
	if err != nil {
		logging.Errorw("stmt_prepare_error", "error", err)
		return nil, err
	}

	rows, err := stmt.QueryContext(ctx, args...)
	dur := time.Since(start)

	if err != nil {
		// Check if this is a connection-level error; if so, remove from cache and retry without cache
		if isConnectionError(err) {
			stmtCache.removeByKey(key)
			logging.Warnw("stmt_cache_connection_error_retry", "error", err)
			return Query(ctx, query, args...)
		}
		logging.Errorw("db_query_error", "duration_ms", dur.Milliseconds(), "error", err)
		return nil, err
	}

	if int(dur.Milliseconds()) >= logging.SlowQueryThresholdMs() {
		logging.Warnw("db_query_slow", "duration_ms", dur.Milliseconds(), "cached", true)
	}

	return rows, nil
}

// ExecWithCache executes a statement using cached prepared statement
func ExecWithCache(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if stmtCache == nil || !stmtCache.enabled {
		return Exec(ctx, query, args...)
	}

	start := time.Now()
	key := hashQuery(query)
	stmt, err := stmtCache.getOrPrepare(ctx, query)
	if err != nil {
		logging.Errorw("stmt_prepare_error", "error", err)
		return nil, err
	}

	result, err := stmt.ExecContext(ctx, args...)
	dur := time.Since(start)

	if err != nil {
		// Check if this is a connection-level error; if so, remove from cache and retry without cache
		if isConnectionError(err) {
			stmtCache.removeByKey(key)
			logging.Warnw("stmt_cache_connection_error_retry", "error", err)
			return Exec(ctx, query, args...)
		}
		logging.Errorw("db_exec_error", "duration_ms", dur.Milliseconds(), "error", err)
		return nil, err
	}

	if int(dur.Milliseconds()) >= logging.SlowQueryThresholdMs() {
		logging.Warnw("db_exec_slow", "duration_ms", dur.Milliseconds(), "cached", true)
	}

	return result, nil
}

// GetStmtCacheStats returns prepared statement cache statistics
func GetStmtCacheStats() map[string]interface{} {
	if stmtCache == nil {
		return map[string]interface{}{"enabled": false}
	}
	return stmtCache.Stats()
}

// ClearStmtCache clears all cached prepared statements
func ClearStmtCache() {
	if stmtCache != nil {
		stmtCache.Clear()
	}
}

// isConnectionError checks if the error indicates a connection-level problem
// that warrants removing the cached statement and retrying.
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}

	// Check for sql.ErrConnDone which indicates the connection was closed
	if errors.Is(err, sql.ErrConnDone) {
		return true
	}

	// Check error message for common connection-related patterns
	errStr := strings.ToLower(err.Error())
	connectionPatterns := []string{
		"connection",
		"broken pipe",
		"reset by peer",
		"eof",
		"closed",
		"invalid connection",
		"bad connection",
		"driver: bad connection",
	}

	for _, pattern := range connectionPatterns {
		if strings.Contains(errStr, pattern) {
			return true
		}
	}

	return false
}
