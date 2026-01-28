# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

DM Gateway is a Go HTTP gateway service for DamMeng (达梦) DM8 database. It provides a unified HTTP interface (`/db`) for executing SQL operations, designed for integration with upstream services (e.g., Rust backends).

**Key characteristics:**
- Pure Go build (`CGO_ENABLED=0`), no system library dependencies
- Local DM driver in `dm/` subdirectory (official DamMeng Go driver with stub implementations for non-CGO builds)
- Target platform: Kylin Linux (CentOS-like), x86_64

## Build & Run Commands

```bash
# Development - run directly
go run cmd/gateway/main.go

# Build for Linux (production)
make package              # Creates dist/dm-gateway-linux-amd64-*.tgz

# Build binary only
make build-linux          # Output: dist/release-linux-amd64/dm-gateway-linux

# View version info
make version

# Clean build artifacts
make clean
```

## Architecture

```
go-gateway/
├── cmd/gateway/main.go          # Entry point: server setup, graceful shutdown
├── internal/
│   ├── api/handlers.go          # HTTP handlers (/health, /db, /init, /meta/tables)
│   ├── api/sqlmeta.go           # SQL metadata extraction for logging
│   ├── config/config.go         # Environment variable loading, DSN construction
│   ├── db/db.go                 # Database connection pool, query execution
│   ├── db/stmt_cache.go         # Prepared statement caching
│   ├── db/meta.go               # Table metadata queries
│   ├── cache/result_cache.go    # LRU result cache for SELECT queries
│   ├── models/types.go          # Request/response structs (DbRequest, DbResponse, etc.)
│   ├── security/auth.go         # API key validation, IP whitelist
│   ├── security/context.go      # Auth info context propagation
│   ├── logging/logging.go       # Structured logging
│   ├── logging/stats.go         # Periodic stats reporting
│   ├── audit/audit.go           # Operation audit buffer
│   └── version/version.go       # Build version info (injected via ldflags)
├── dm/                          # Local DamMeng Go driver module
├── migrations/                  # Database migration scripts
└── Makefile                     # Build automation with version injection
```

## Request Flow

```
HTTP Request → security.RequireAuth (IP + API key check)
             → api.handleDB
             → Parse SQL metadata (op type, table name)
             → Check read/write authorization
             → Check result cache (SELECT only)
             → db.QueryWithCache / db.ExecWithCache
             → Response with audit logging
```

## Key Design Patterns

1. **Unified SQL endpoint**: Single `/db` endpoint handles SELECT/INSERT/UPDATE/DELETE/DDL. Operation type is detected from SQL parsing.

2. **Read/Write separation**: `READ_ONLY=true` (default) blocks all non-SELECT operations. Write operations require either `READ_ONLY=false` or a separate write API key (`DM_API_KEY_WRITE`).

3. **Prepared statement caching**: `internal/db/stmt_cache.go` caches prepared statements for repeated queries.

4. **Result caching**: Optional LRU cache for SELECT results (`ENABLE_RESULT_CACHE`). Cache hit returns `X-Cache-Hit: true` header.

5. **Request slot limiting**: `MAX_CONCURRENT_REQUESTS` controls concurrent `/db` requests via buffered channel.

## Configuration

All configuration via environment variables. Key ones:

- **Database**: `DM_DSN` (full DSN) or `DM_HOST/DM_PORT/DM_USER/DM_PASSWORD`
- **Security**: `DM_API_KEY`, `DM_API_KEY_WRITE`, `ALLOWED_IPS`, `READ_ONLY`
- **Pool**: `DB_MAX_OPEN`, `DB_MAX_IDLE`, `DB_POOL_AUTO` (auto-size based on CPU)
- **Limits**: `MAX_CONCURRENT_REQUESTS`, `MAX_RESULT_ROWS`, `DB_QUERY_TIMEOUT_MS`
- **Caching**: `ENABLE_STMT_CACHE`, `ENABLE_RESULT_CACHE`, `RESULT_CACHE_TTL`

See `.env.example` for full list with defaults.

## API Endpoints

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/health` | POST | Health check (requires API key) |
| `/db` | POST | Execute SQL (SELECT/INSERT/UPDATE/DELETE/DDL) |
| `/init` | POST | Schema/data initialization (internal only) |
| `/meta/tables` | GET | List tables with row count estimates |

## DM Driver Notes

The `dm/` directory contains the DamMeng Go driver as a local module (`replace dm => ./dm` in go.mod). Files use obfuscated naming (`z*.go`). Key integration points:

- `dm.DmBlob`, `dm.DmClob`, `dm.DmTimestamp`, `dm.DmDecimal` - Custom types requiring special handling in `handlers.go:convertDMValue()`
- `dm.NewOperationLogger()` - Async operation logging to database
- `dm.AutoInitialize()` - Auto-create system tables on startup
