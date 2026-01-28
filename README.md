# DM Gateway

A lightweight HTTP gateway service for DamMeng (达梦) DM8 database, written in Go. Provides a unified REST API for SQL operations.

## Features

- **Unified SQL Endpoint**: Single `/db` endpoint for SELECT/INSERT/UPDATE/DELETE/DDL operations
- **Authentication**: API key authentication with read/write key separation
- **IP Whitelist**: Configurable IP-based access control with CIDR support
- **Connection Pooling**: Built-in database connection pool with auto-tuning option
- **Prepared Statement Cache**: LRU cache for prepared statements (20-50% performance boost)
- **Result Cache**: Optional in-memory LRU cache for SELECT queries with TTL
- **Request Rate Limiting**: Channel-based concurrent request limiting
- **Audit Logging**: Operation logging with optional database persistence
- **Graceful Shutdown**: Clean shutdown with request draining
- **Health Checks**: `/health` and `/health/detail` endpoints with runtime metrics

## Quick Start

### Build

```bash
# Build for Linux (production)
make package              # Creates dist/dm-gateway-linux-amd64-*.tgz

# Development
go run cmd/gateway/main.go
```

### Configuration

Set environment variables (see `.env.example` for full list):

```bash
# Required
DM_HOST=localhost
DM_PORT=5237
DM_USER=SYSDBA
DM_PASSWORD=<your-password>
DM_API_KEY=<your-api-key>

# Optional
PORT=8080
READ_ONLY=true
MAX_CONCURRENT_REQUESTS=100
ENABLE_STMT_CACHE=true
ENABLE_RESULT_CACHE=false
```

### Run

```bash
./dm-gateway
```

## API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/health` | POST | Basic health check |
| `/health/detail` | GET | Detailed health with metrics |
| `/db` | POST | Execute SQL operations |
| `/init` | POST | Schema/data initialization |
| `/meta/tables` | GET | List tables with row counts |

### Example: Query

```bash
curl -X POST http://localhost:8080/db \
  -H "X-API-Key: your-api-key" \
  -H "Content-Type: application/json" \
  -d '{"sql": "SELECT * FROM users WHERE id = ?", "params": [1]}'
```

### Response Format

```json
{
  "success": true,
  "message": "Query returned 1 rows",
  "data": [{"id": 1, "name": "admin"}],
  "count": 1
}
```

## Architecture

```
cmd/gateway/main.go          # Entry point
internal/
├── api/handlers.go          # HTTP handlers
├── api/sqlmeta.go           # SQL metadata extraction
├── config/config.go         # Configuration management
├── db/db.go                 # Database connection pool
├── db/stmt_cache.go         # Prepared statement cache
├── cache/result_cache.go    # Query result cache
├── security/auth.go         # Authentication & IP whitelist
├── logging/                 # Structured logging
└── audit/                   # Operation audit
dm/                          # DamMeng Go driver (local module)
```

## Security Notes

- Always change the default API key (`DM_API_KEY=change-me`)
- Use `READ_ONLY=true` (default) to prevent write operations
- Configure `ALLOWED_IPS` to restrict access by IP/CIDR
- Set `DM_API_KEY_WRITE` for separate write authentication

## License

Internal use only.
