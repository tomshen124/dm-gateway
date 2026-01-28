# DM Gateway - Go Implementation

达梦数据库网关服务，使用 Go 实现，提供统一的 HTTP 接口访问 DM8 数据库，可直接对接第三方后端或由内部服务调用。

## 功能特性

- **统一接口**: 单个 `/db` 接口处理所有SQL操作（SELECT/INSERT/UPDATE/DELETE/DDL）
- **数据库初始化**: `/init` 接口支持表结构和数据初始化（仅内部使用）
- **健康检查**: `/health` 接口检测网关和数据库连接状态
- **API Key认证**: `X-API-Key` 头部认证（支持读/写分权或单 Key 读写）
- **连接池**: 内置数据库连接池管理
- **超时控制**: 可配置的查询超时
- **日志可观测**: 记录操作类型/表名、行数/影响数、调用方指纹（key_id）与 IP 等（不落地敏感值）
- **内置监控**: 轻量级运行指标，每5分钟输出统计信息到日志
- **自动告警**: 连接池压力、慢查询等异常自动输出告警日志
- **🆕 性能优化**: SQL 预编译语句缓存，重复查询性能提升 20-50%
- **🆕 查询结果缓存**: 可选的内存 LRU 缓存，针对重复 SELECT 自动命中（可配 TTL/容量，命中返回 `X-Cache-Hit: true`）
- **🆕 元数据接口**: `/meta/tables` 返回当前 Schema 下的表名与行数估算，便于看板与上游展示
- **🆕 日志轮转**: 按天自动轮转日志文件，自动清理旧日志
- **🆕 优雅关闭**: 支持 graceful shutdown，确保请求完整处理

## 项目结构

```
go-gateway/
├── cmd/gateway/main.go                 # 程序入口
├── internal/
│   ├── api/handlers.go                 # HTTP 处理器
│   ├── api/sqlmeta.go                  # SQL 元信息提取（日志用）
│   ├── config/config.go                # 配置管理
│   ├── db/db.go                        # 数据库连接
│   ├── logging/logging.go              # 日志
│   ├── models/types.go                 # 请求/响应类型
│   └── security/{auth.go,context.go}   # 认证/上下文指纹
├── dm/                                  # 达梦 Go 驱动（本地模块）
├── Makefile                             # 一键打包/版本注入
├── dist/release-linux-amd64/            # 发行目录（脚本/示例/二进制）
├── API.md                               # API 文档（含对接速览）
├── DEPLOY.md                            # 部署文档
└── .env.example                         # 环境变量示例
```

## 构建与打包

一键打包（含版本信息注入）：

```bash
make package              # 输出 dist/dm-gateway-linux-amd64.tgz
make version              # 查看 Version/Commit/Date
```

## 配置与运行

- 生产推荐使用 `dist/release-linux-amd64/start.sh`：首次启动自动生成并持久化密钥（`./keys/dm-gateway.key`）。
- 关键环境变量：
  - 认证与访问：`DM_API_KEY`、`DM_API_KEY_WRITE`（可选）、`ALLOWED_IPS`、`READ_ONLY`（默认 `true`，需显式关闭才允许写）、`SINGLE_KEY`。使用发行包中的 `start.sh` 时会自动生成并读取密钥文件。
  - 数据库：`DM_DSN` 或 `DM_HOST/DM_PORT/DM_USER/DM_PASSWORD/DM_DATABASE`
  - 服务：`HOST`、`PORT`
  - 超时/连接池：`DB_QUERY_TIMEOUT_MS`、`DB_MAX_OPEN/IDLE`、`DB_CONN_LIFETIME_MS`，或开启 `DB_POOL_AUTO=true` 按 CPU 核数自动设定池大小（仍可通过 `DB_MAX_OPEN/IDLE` 覆盖）
  - 限流与结果保护：`MAX_CONCURRENT_REQUESTS`（接口级并发槽位），`MAX_RESULT_ROWS`（单次查询返回的最大行数，0 表示不限制）
  - 结果缓存（可选）：`ENABLE_RESULT_CACHE`（默认 `false`）、`RESULT_CACHE_TTL`（秒）、`RESULT_CACHE_MAX_ENTRIES`（容量）；命中会返回 `X-Cache-Hit: true`
  - 日志：`LOG_LEVEL`、`LOG_FORMAT`、`LOG_SLOW_QUERY_MS`、`REQUEST_LOG`
  - 追踪与审计：`REQUEST_ID_HEADER`、`LOG_PAYLOAD_PREVIEW`、`PAYLOAD_PREVIEW_MAX_FIELDS`、`OPERATION_LOG_BUFFER_SIZE`、`OPERATION_LOG_TO_DB`（搭配 `OPERATION_LOG_BATCH_SIZE`、`OPERATION_LOG_FLUSH_MS`、`OPERATION_LOG_WORKERS`、`OPERATION_LOG_CHAN_SIZE`、`OPERATION_LOG_SQL_STATS` 调整落库与统计能力）
  - 运维：`ALLOW_START_WITHOUT_DB`、`DB_AUTO_CREATE_TABLES`（默认开启，启动时自动建表）

开发模式直接运行：

```bash
go run cmd/gateway/main.go
```

## 运行

```bash
# 开发模式
go run cmd/gateway/main.go

# 编译运行
go build -o dm-gateway cmd/gateway/main.go
./dm-gateway
```

## API 接口

### 1. 健康检查
```http
POST /health
X-API-Key: your-api-key
```

### 2. 数据库操作
```http
POST /db
X-API-Key: your-api-key
Content-Type: application/json

{
  "sql": "SELECT * FROM users WHERE id = ?",
  "params": [123],
  "options": {
    "timeout_ms": 30000,
    "limit": 100
  }
}
```

### 3. 数据库初始化（内部使用）
```http
POST /init
X-API-Key: your-api-key
Content-Type: application/json

{
  "init_type": "full",
  "schema_sql": "CREATE TABLE users (id INT PRIMARY KEY, name VARCHAR(100))",
  "data_sql": "INSERT INTO users (name) VALUES ('admin')"
}
```

> 注：`drop_existing` 字段当前版本尚未实现，文档中仅保留作为预留字段。

### 4. 元数据（表列表 + 估算行数）
```http
GET /meta/tables
X-API-Key: your-api-key
```

响应示例：
```json
{
  "success": true,
  "tables": [
    {"table_name": "USERS", "row_count": 1234},
    {"table_name": "ORDERS", "row_count": 567}
  ]
}
```

> 用于看板/监控展示当前 Schema 下表名与行数估算，不支持写操作。

## 客户端示例（Rust）

```rust
use serde_json::json;

async fn db_query(sql: &str, params: Option<Vec<serde_json::Value>>) -> Result<DbResponse> {
    let resp = client.post("http://gateway:8080/db")
        .header("X-API-Key", api_key)
        .json(&json!({
            "sql": sql,
            "params": params
        }))
        .send().await?;
    
    let result: DbResponse = resp.json().await?;
    
    if result.success {
        println!("Success: {}", result.message);
        // 处理 result.data 或 result.affected
    } else {
        eprintln!("Error: {}", result.error_detail.unwrap_or_default());
    }
    
    Ok(result)
}
```

## 响应格式

所有接口返回统一的JSON格式，包含：
- `success`: 操作是否成功
- `message`: 状态描述
- `data`: 查询结果（SELECT时）
- `count`: 结果行数（SELECT时）
- `affected`: 影响行数（DML时）
- `error_code/error_detail`: 错误信息（失败时）

更多细节与第三方对接说明，见 `API.md` 顶部“对接速览”。

### 请求追踪与审计

- 网关会尝试从 `REQUEST_ID_HEADER`（默认 `X-Request-ID`）读取请求号；缺失时自动生成，并在响应头中返回同名 Header，便于端到端排查。
- `/db` 日志新增 `request_id`、`sql_hash`、`payload_preview`（受 `LOG_PAYLOAD_PREVIEW`/`PAYLOAD_PREVIEW_MAX_FIELDS` 控制）等字段，可快速定位“哪个调用修改了哪张表”。
- 若启用 `OPERATION_LOG_TO_DB=true`，上述信息会异步写入自动建表生成的 `gateway_operation_log`，缓冲大小由 `OPERATION_LOG_BATCH_SIZE/FLUSH_MS/...` 控制；同时也可通过 `OPERATION_LOG_BUFFER_SIZE` 在内存中保留近期记录。
