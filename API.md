# DM Gateway（Go）- 概述与 API 文档

## 对接速览（给第三方系统）

- 基础地址：由我方提供，例如 `http://<host>:8080`
- 认证：所有接口都必须携带 `X-API-Key: <我方下发的密钥>`，并使用 `Content-Type: application/json`
- 白名单：若启用 IP 白名单，请将你方出口 IP 或网段发给我们加入允许列表
- 可用接口：
  - `POST /health` 健康检查（需带 Key）
  - `POST /db` 统一 SQL（SELECT/INSERT/UPDATE/DELETE/DDL）
  - `GET /meta/tables` 获取当前 Schema 下的表名与行数估算
  - 注：`/init` 仅内部运维使用，不对第三方开放
- 请求示例：
  - SELECT：`{"sql":"SELECT id,name FROM users WHERE id = ?","params":[123],"options":{"timeout_ms":30000,"limit":100}}`
  - 写入：`{"sql":"INSERT INTO users(id,name) VALUES(?,?)","params":[1,"alice"]}`
- 返回与错误：
  - 成功：`HTTP 200` 且 `{"success":true,...}`
  - 认证失败：`HTTP 401`（缺少/错误的 `X-API-Key`）
  - 授权/策略：`HTTP 403`（不在白名单、只读模式、或写 Key 不匹配）
  - 参数错误：`HTTP 400`（JSON 格式/必填字段）
  - 数据库/业务错误：`HTTP 200` + `{"success":false,"error_detail":"..."}`
- 超时与保护：
  - 全局超时 30s，单次可用 `options.timeout_ms` 覆盖
  - 建议 SELECT 使用 `options.limit` 控制返回行数
- 使用建议：
  - 占位符使用 `?` + `params` 传参，避免 SQL 注入
  - 建议在请求中设置 `User-Agent` 便于排查
  - 经反向代理（如 Nginx）时需透传自定义头：`proxy_set_header X-API-Key $http_x_api_key;`

本服务是一个面向达梦 DM8 数据库的 HTTP 网关，提供统一、简单且可靠的 SQL 执行接口，供上游（如 Rust 服务）通过 HTTP 调用完成 CRUD 及初始化操作。

- 目标平台：Kylin Linux（CentOS-like），x86_64
- 数据库：DM8
- 实现语言：Go（纯 Go 构建，默认禁用 CGO，无系统库依赖）
- 驱动：官方 DM Go 驱动（`./dm/`），在无 CGO 构建时对第三方加密模块做了桩实现（不影响常规连接与 CRUD）

## 架构与工作方式

调用链路（简化）：

Rust/Client → HTTP → `cmd/gateway/main.go` → `internal/api/handlers.go` → `database/sql` + DM 驱动 → DM8

- 连接池：使用 `database/sql` 内置连接池，支持环境变量配置
- 超时：每次请求带有 context 超时，可在请求体中覆盖
- 认证：统一使用 `X-API-Key` 头部校验

目录/模块要点：
- `internal/api/handlers.go`：HTTP 路由与处理器
- `internal/models/types.go`：请求/响应结构体
- `internal/db/db.go`：数据库连接、连接池和执行封装
- `internal/security/auth.go`：认证中间件（`X-API-Key`）
- `internal/config/config.go`：环境变量装载与 DSN 构造

## 认证与访问控制

所有接口必须携带请求头：

```
X-API-Key: <your-api-key>
```

- 认证失败：HTTP 401（Key 缺失或不匹配）
- 访问控制：IP 白名单（`ALLOWED_IPS`）优先于密钥校验，不在白名单将返回 403
- 只读模式：`READ_ONLY=true` 时，非 SELECT 写操作一律 403
- 单 Key 读写：`READ_ONLY=false` 时默认 `SINGLE_KEY=true`，写 Key 等于读 Key（由启动脚本管理）
- 固定密钥文件：可通过 `DM_API_KEY_FILE`/`DM_API_KEY_WRITE_FILE` 指定密钥文件路径（首次启动未提供时自动生成并持久化）

## 超时策略

- 全局默认查询超时：`DB_QUERY_TIMEOUT_MS`（环境变量）
- 请求级覆盖：请求体 `options.timeout_ms`

## API 列表

### 1. 健康检查

- 方法与路径：`POST /health`
- 认证：需要 `X-API-Key`
- 请求体：无
- 响应（`internal/models.HealthResponse`）：

```json
{
  "ok": true,
  "message": "Gateway ready"
}
```

- 语义：
  - `ok=true` 表示服务可达且能 `Ping` 数据库
  - `ok=false` 表示数据库不可达或配置有误，`message` 给出错误描述

### 2. 统一 SQL 接口

- 方法与路径：`POST /db`
- 认证：需要 `X-API-Key`
- 请求体（`internal/models.DbRequest`）：

```json
{
  "sql": "SELECT id, name FROM users WHERE id = ?",
  "params": [123],
  "options": {
    "timeout_ms": 30000,
    "limit": 100
  }
}
```

- 字段说明：
  - `sql`：需要执行的 SQL，支持 `?` 占位符
  - `params`：占位符参数数组
  - `options.timeout_ms`：本次请求的超时（毫秒，优先于全局）
  - `options.limit`：仅对 SELECT 生效，用于限制接口层返回的行数（建议用于保护客户端内存）

- 响应（`internal/models.DbResponse`）：
  - SELECT 示例：

```json
{
  "success": true,
  "message": "Query returned 1 rows",
  "data": [
    { "id": 123, "name": "张三" }
  ],
  "count": 1
}
```

  - DML/DDL 示例（INSERT/UPDATE/DELETE/CREATE/ALTER...）：

```json
{
  "success": true,
  "message": "Operation completed, 1 rows affected",
  "affected": 1
}
```

  - 错误示例：

```json
{
  "success": false,
  "message": "Database operation failed",
  "error_detail": "unique constraint violated"
}
```

- 返回码与错误语义：
  - 401 Unauthorized：未提供或错误的 `X-API-Key`
  - 403 Forbidden：不在 IP 白名单，或 `READ_ONLY=true` 阻止写入，或无写权限
  - 400 Bad Request：请求体/必填字段错误
  - 200 OK + `success=false`：数据库或内部错误（详见 `error_detail`）

### 3. 初始化接口

仅内部/运维使用，不对第三方系统开放。

- 方法与路径：`POST /init`
- 认证：需要 `X-API-Key`
- 请求体（`internal/models.InitRequest`）：

```json
{
  "init_type": "full",         // "schema" | "data" | "full"
  "schema_sql": "CREATE TABLE users(id INT PRIMARY KEY, name VARCHAR(100))",
  "data_sql": "INSERT INTO users(id, name) VALUES (1, 'admin')"
}
```

- 响应（`internal/models.InitResponse`）：

```json
{
  "success": true,
  "operations_performed": ["Schema creation", "Data initialization"],
  "execution_time_ms": 123
}
```

- 说明：
  - 以事务执行（`BeginTx` → 多条 SQL → `Commit`），失败自动回滚
  - 超时默认沿用全局/请求级设置（建议对初始化适当放宽）
  - `drop_existing` 字段当前版本尚未实现，仅作为预留字段

### 4. 元数据接口：表列表与行数估算

- 方法与路径：`GET /meta/tables`
- 认证：需要 `X-API-Key`
- 请求体：无
- 响应示例：

```json
{
  "success": true,
  "tables": [
    { "table_name": "USERS", "row_count": 1234 },
    { "table_name": "ORDERS", "row_count": 567 }
  ]
}
```

- 说明：
  - 返回当前 Schema 下的所有表名及 `NUM_ROWS` 估算值（来自 `USER_TABLES`）
  - 仅查询，无写操作

## 环境变量

- 认证与访问控制：
  - `ALLOWED_IPS`：CSV 的 IP/CIDR 白名单（如 `127.0.0.1/32,::1/128`），留空为不限制
  - `TRUST_PROXY`：在反代（Nginx）后面时，信任 `X-Forwarded-For`/`X-Real-IP`
  - `READ_ONLY`：只读开关（默认 `true`，需显式设为 `false` 才允许写操作）
  - `DM_API_KEY_FILE`、`DM_API_KEY_WRITE_FILE`：发行包中的 `start.sh` 脚本会利用这些路径自动生成或读取密钥，并写入进程环境（核心程序本身不直接读取文件）
  - `SINGLE_KEY`：单 Key 读写开关（默认 true，仅 `READ_ONLY=false` 生效）
- 数据库（两种方式任选其一）：
  - `DM_DSN`：完整 DSN（优先级更高）
    - 例：`dm://user:pass@host:port?autoCommit=true`
  - 或分散参数（由程序拼接 DSN）：
    - `DM_HOST`（默认 `127.0.0.1`），`DM_PORT`（默认 `5237`），`DM_USER`，`DM_PASSWORD`，`DM_DATABASE`
- 服务：
  - `HOST`（默认 `127.0.0.1`），`PORT`（默认 `8080`）
- 连接池：
  - `DB_MAX_OPEN`（默认 10），`DB_MAX_IDLE`（默认 2），`DB_CONN_LIFETIME_MS`（默认 300000）；设 `DB_POOL_AUTO=true` 时按 CPU 核数自动估算池大小（仍可用 `DB_MAX_OPEN/IDLE` 覆盖）
- 限流与结果保护：
  - `MAX_CONCURRENT_REQUESTS`：最大并发请求数（默认 100，设为 0 关闭限制）
  - `MAX_RESULT_ROWS`：查询结果返回行数上限（默认 1000，设为 0 表示不限制）
- 追踪与审计：
  - `REQUEST_ID_HEADER`：从请求头提取/回传的请求号 Header（默认 `X-Request-ID`）
  - `LOG_PAYLOAD_PREVIEW`、`PAYLOAD_PREVIEW_MAX_FIELDS`：控制是否输出参数摘要及展示字段数量
  - `OPERATION_LOG_BUFFER_SIZE`：在内存中保留的最近审计条数（0 表示关闭）
  - `OPERATION_LOG_TO_DB` 及 `OPERATION_LOG_BATCH_SIZE`/`OPERATION_LOG_FLUSH_MS`/`OPERATION_LOG_WORKERS`/`OPERATION_LOG_CHAN_SIZE`/`OPERATION_LOG_SQL_STATS`：是否将审计信息落库及相关批处理参数
- 超时：
  - `DB_QUERY_TIMEOUT_MS`（默认 30000）
  - `ALLOW_START_WITHOUT_DB`：数据库未通时是否允许服务先启动（默认 false）
  - `DB_AUTO_CREATE_TABLES`：启动时是否自动检查/创建系统表（默认 true，可设为 `false` 禁用）

## 数据类型与注意事项

- BLOB/CLOB：驱动会将部分列值返回为 `[]byte`，本网关会将其转为 `string` 返回；如需保留二进制，请在 SQL 端做必要的转换或在上游约定字段
- NULL 值：将按 `database/sql` 的默认扫描规则处理，可能表现为 `null` 或类型默认值
- 占位符：使用 `?` 以利用驱动的参数绑定，避免 SQL 注入风险
- 多语句/批量：可通过多次调用 `/db` 实现；如需事务性批量可扩展 `/db/batch`（后续可加）

## 性能与稳定性建议

- 合理设置连接池（`DB_MAX_OPEN`/`DB_MAX_IDLE`/`DB_CONN_LIFETIME_MS`）
- 对大查询使用 `options.limit` 做保护
- 打开慢查询日志与指标（后续可扩展 Prometheus 指标）

## 日志与可观测性

### 日志配置
- 开关与格式：通过环境变量控制
  - `REQUEST_LOG`：是否记录请求日志（默认 true）
  - `LOG_LEVEL`：`debug|info|warn|error`
  - `LOG_FORMAT`：`text|json`
  - `LOG_SLOW_QUERY_MS`：慢查询阈值（毫秒）

### 请求日志
`/db` 请求日志（不包含完整 SQL，仅记录元数据）：
  - `success`、`select`、`params_len`、`limit`、`count`（SELECT）、`affected`（DML/DDL）
  - `op`（操作类型：SELECT/INSERT/UPDATE/DELETE/DDL）
  - `table`（主表名，尽力解析）
  - `cols`（INSERT 指定的列数）
  - `duration_ms`、`remote`、`ua`
  - `key_id`（API Key 指纹，安全哈希）、`key_type`（read|write）
  - `request_id`、`sql_hash`、`queue_wait_ms`、`timeout_ms`
  - `payload_preview`（受 `LOG_PAYLOAD_PREVIEW` 控制，仅输出指定数量的字段摘要）
  - 错误请求会有额外的告警日志：`/db_invalid_json`、`/db_missing_sql`、`/db_write_forbidden_readonly`、`/db_write_forbidden_wrong_key`

`/init` 请求日志：
  - `success`、`ops`（执行的步骤数）、`duration_ms`、`remote`、`ua`、`key_id`、`key_type`

`/health` 请求日志：
  - `ok`、`duration_ms`、`remote`、`ua`、`key_id`、`key_type`；当方法不被允许时记录 `/_method_not_allowed` 告警

所有成功或失败的 `/db` 请求都会在响应头中回写 `REQUEST_ID_HEADER`（默认 `X-Request-ID`），便于前后端联合排查。

### 监控日志（内置轻量级监控）

#### 系统信息（启动时）
```json
{"level":"info","msg":"system_info","go_version":"go1.22","num_cpu":8,"arch":"amd64","os":"linux"}
```

#### 运行统计（每5分钟）
```json
{
  "level":"info",
  "msg":"gateway_stats",
  "uptime_hours":2.5,
  "total_requests":12345,
  "failed_requests":5,
  "slow_requests":23,
  "goroutines":45,
  "memory_mb":52,
  "gc_count":120,
  "db_open":8,
  "db_idle":2,
  "db_in_use":6,
  "db_wait_count":0,
  "db_wait_duration_ms":0
}
```

#### 性能告警
数据库慢操作：
  - 查询：`db_query_slow`（附 `duration_ms`）
  - 执行：`db_exec_slow`（附 `duration_ms`）

连接池压力：
```json
{"level":"warn","msg":"connection_pool_pressure","wait_count":150,"open_connections":20,"max_open":20}
```

### 日志分析示例
```bash
# 查看运行统计
grep "gateway_stats" dm-gateway-*.log | tail -1 | jq

# 分析慢查询
grep "db_query_slow\|db_exec_slow" dm-gateway-*.log | jq '.fields.duration_ms'

# 统计错误率
grep "gateway_stats" dm-gateway-*.log | tail -1 | \
  jq -r '.fields | (.failed_requests / .total_requests * 100)'
```

## 版本与兼容性

- DM 驱动版本：见 `./dm/VERSION`
- DM 版本：DM8（已在生产验证）
- 构建：默认纯 Go（`CGO_ENABLED=0`），若需启用“第三方加密插件”，需改用 CGO 构建并按厂商要求部署本地库
