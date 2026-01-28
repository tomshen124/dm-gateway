package cache

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	"dm-gateway/internal/models"
)

// ResultCache implements a thread-safe LRU cache for query results
type ResultCache struct {
	capacity         int
	ttl              time.Duration
	maxEntryRows     int
	mu               sync.Mutex
	cache            map[string]*cacheEntry
	lru              *list.List
	hits             int64
	misses           int64
	skippedLargeRows int64 // count of entries skipped due to row limit
}

type cacheEntry struct {
	key       string
	response  models.DbResponse
	element   *list.Element
	expiresAt time.Time
}

var globalCache *ResultCache
var globalMaxEntryRows int
var once sync.Once

// Init initializes the global result cache
func Init(capacity int, ttlSeconds int) {
	once.Do(func() {
		if capacity <= 0 {
			return
		}
		globalCache = &ResultCache{
			capacity:     capacity,
			ttl:          time.Duration(ttlSeconds) * time.Second,
			maxEntryRows: globalMaxEntryRows,
			cache:        make(map[string]*cacheEntry, capacity),
			lru:          list.New(),
		}
	})
}

// SetMaxEntryRows sets the maximum number of rows to cache per entry.
// Must be called before Init() for the setting to take effect.
func SetMaxEntryRows(maxRows int) {
	globalMaxEntryRows = maxRows
	if globalCache != nil {
		globalCache.mu.Lock()
		globalCache.maxEntryRows = maxRows
		globalCache.mu.Unlock()
	}
}

// Get returns a cached response if available and not expired
func Get(sql string, params []interface{}, opts *models.DbOptions) (models.DbResponse, bool) {
	if globalCache == nil {
		return models.DbResponse{}, false
	}
	return globalCache.get(GenerateKey(sql, params, opts))
}

// Set adds a response to the cache
func Set(sql string, params []interface{}, opts *models.DbOptions, resp models.DbResponse) {
	if globalCache == nil {
		return
	}
	globalCache.set(GenerateKey(sql, params, opts), resp)
}

// ShouldCache returns true if the response is eligible for caching based on row count
func ShouldCache(resp models.DbResponse, maxRows int) bool {
	if maxRows <= 0 {
		return true // no limit configured
	}
	if resp.Count == nil {
		return true // no count means likely not a SELECT result
	}
	return *resp.Count <= maxRows
}

// GenerateKey creates a unique cache key from SQL and parameters
func GenerateKey(sql string, params []interface{}, opts *models.DbOptions) string {
	// include request options to avoid reusing truncated results across different limits/timeouts
	payload := struct {
		SQL       string        `json:"sql"`
		Params    []interface{} `json:"params,omitempty"`
		Limit     int           `json:"limit,omitempty"`
		TimeoutMs int           `json:"timeout_ms,omitempty"`
	}{
		SQL:    sql,
		Params: params,
	}
	if opts != nil {
		payload.Limit = opts.Limit
		payload.TimeoutMs = opts.TimeoutMs
	}

	h := sha256.New()
	// Ignore error, best effort key generation; params/options should be JSON serializable
	if b, err := json.Marshal(payload); err == nil {
		h.Write(b)
	} else {
		h.Write([]byte(sql))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (c *ResultCache) get(key string) (models.DbResponse, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if entry, ok := c.cache[key]; ok {
		if time.Now().After(entry.expiresAt) {
			c.remove(entry)
			c.misses++
			return models.DbResponse{}, false
		}
		c.lru.MoveToFront(entry.element)
		c.hits++
		return entry.response, true
	}
	c.misses++
	return models.DbResponse{}, false
}

func (c *ResultCache) set(key string, resp models.DbResponse) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Check row limit - skip caching large result sets
	if c.maxEntryRows > 0 && resp.Count != nil && *resp.Count > c.maxEntryRows {
		c.skippedLargeRows++
		return
	}

	if entry, ok := c.cache[key]; ok {
		entry.response = resp
		entry.expiresAt = time.Now().Add(c.ttl)
		c.lru.MoveToFront(entry.element)
		return
	}

	now := time.Now()
	c.purgeExpiredLocked(now)

	if c.lru.Len() >= c.capacity {
		c.evictOldest()
	}

	entry := &cacheEntry{
		key:       key,
		response:  resp,
		expiresAt: now.Add(c.ttl),
	}
	entry.element = c.lru.PushFront(entry)
	c.cache[key] = entry
}

func (c *ResultCache) remove(entry *cacheEntry) {
	c.lru.Remove(entry.element)
	delete(c.cache, entry.key)
}

func (c *ResultCache) evictOldest() {
	oldest := c.lru.Back()
	if oldest != nil {
		entry := oldest.Value.(*cacheEntry)
		c.remove(entry)
	}
}

// purgeExpiredLocked removes expired entries from the tail; caller must hold the lock
func (c *ResultCache) purgeExpiredLocked(now time.Time) {
	for {
		oldest := c.lru.Back()
		if oldest == nil {
			return
		}
		entry := oldest.Value.(*cacheEntry)
		if now.Before(entry.expiresAt) {
			return
		}
		c.remove(entry)
	}
}

// Stats returns cache statistics
func Stats() map[string]interface{} {
	if globalCache == nil {
		return map[string]interface{}{"enabled": false}
	}
	globalCache.mu.Lock()
	defer globalCache.mu.Unlock()

	total := globalCache.hits + globalCache.misses
	hitRate := 0.0
	if total > 0 {
		hitRate = float64(globalCache.hits) / float64(total) * 100
	}

	return map[string]interface{}{
		"enabled":           true,
		"size":              len(globalCache.cache),
		"capacity":          globalCache.capacity,
		"max_entry_rows":    globalCache.maxEntryRows,
		"hits":              globalCache.hits,
		"misses":            globalCache.misses,
		"hit_rate":          hitRate,
		"skipped_large_rows": globalCache.skippedLargeRows,
	}
}
