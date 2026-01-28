# DM Gateway 生产环境运维指南

基于实际生产环境运行经验整理

## 生产环境配置模板

```bash
# /etc/dm-gateway/dm-gateway-prod.env
# 生产环境推荐配置（已验证）

# 服务监听
HOST=127.0.0.1          # 仅本机访问，通过反代对外
PORT=8080

# 访问控制
ALLOWED_IPS=127.0.0.1/32,10.0.0.0/8,172.16.0.0/12  # 根据实际内网调整
TRUST_PROXY=false       # 如有 Nginx 反代设为 true

# 认证策略
# 仅当需要写操作时关闭只读（默认 true）
READ_ONLY=false         # 允许读写
SINGLE_KEY=true         # 单密钥模式（简化管理）
DM_API_KEY_FILE=/etc/dm-gateway/keys/api.key

# 数据库连接
DM_HOST=<生产数据库IP>
DM_PORT=5237
DM_USER=<数据库用户>
DM_PASSWORD=<数据库密码>
DM_DATABASE=<数据库名>

# 连接池优化（基于实际负载调整）
DB_MAX_OPEN=20          # 最大连接数
DB_MAX_IDLE=5           # 空闲连接数
DB_CONN_LIFETIME_MS=600000  # 连接生命周期 10分钟
DB_QUERY_TIMEOUT_MS=30000   # 查询超时 30秒

# 日志配置
LOG_LEVEL=info          # 生产环境建议 info
LOG_FORMAT=json         # 便于日志系统解析
LOG_SLOW_QUERY_MS=500   # 500ms 以上记录慢查询
REQUEST_LOG=true        # 记录所有请求

# 容错配置
ALLOW_START_WITHOUT_DB=true  # 允许数据库暂时不可用时启动
DB_AUTO_CREATE_TABLES=true   # 默认启用，启动时自动检查/创建系统表
```

## 性能基准（基于实际运行数据）

### 正常响应时间
- **健康检查**: 5-7ms
- **简单查询**: 3-5ms (SELECT 1 FROM DUAL)
- **业务查询**: 4-35ms (带参数查询)
- **DDL操作**: 20-50ms (CREATE/ALTER TABLE)
- **DML操作**: 10-30ms (INSERT/UPDATE/DELETE)

### 性能告警阈值建议
```bash
# 监控告警配置
ALERT_QUERY_TIME_MS=1000     # 查询超过1秒告警
ALERT_ERROR_RATE=0.01        # 错误率超过1%告警
ALERT_INVALID_KEY_RATE=0.1   # 无效密钥请求超过10%告警
```

## 日志监控要点

### 1. 关键指标监控

```bash
# 请求成功率
cat dm-gateway-*.log | jq 'select(.msg=="/db") | .fields.success' | grep -c true
cat dm-gateway-*.log | jq 'select(.msg=="/db") | .fields.success' | grep -c false

# 平均响应时间
cat dm-gateway-*.log | jq 'select(.msg=="/db") | .fields.duration_ms' | awk '{sum+=$1; count++} END {print sum/count}'

# 慢查询统计（>500ms）
cat dm-gateway-*.log | jq 'select(.msg=="/db" and .fields.duration_ms > 500)'

# 无效认证统计
cat dm-gateway-*.log | jq 'select(.msg=="invalid_api_key")' | wc -l
```

### 2. 异常检测脚本

```bash
#!/bin/bash
# /opt/dm-gateway/scripts/check_health.sh

LOG_FILE="/var/log/dm-gateway/dm-gateway-$(date +%Y%m%d)*.log"
ALERT_EMAIL="ops@example.com"

# 检查最近5分钟的错误
ERRORS=$(tail -n 1000 $LOG_FILE | jq 'select(.fields.success==false)' | wc -l)
if [ $ERRORS -gt 10 ]; then
    echo "错误数超过阈值: $ERRORS" | mail -s "DM Gateway 错误告警" $ALERT_EMAIL
fi

# 检查慢查询
SLOW_QUERIES=$(tail -n 1000 $LOG_FILE | jq 'select(.fields.duration_ms > 500)' | wc -l)
if [ $SLOW_QUERIES -gt 5 ]; then
    echo "慢查询数超过阈值: $SLOW_QUERIES" | mail -s "DM Gateway 慢查询告警" $ALERT_EMAIL
fi

# 检查无效认证
INVALID_KEYS=$(tail -n 1000 $LOG_FILE | grep "invalid_api_key" | wc -l)
if [ $INVALID_KEYS -gt 20 ]; then
    echo "无效认证请求过多: $INVALID_KEYS" | mail -s "DM Gateway 安全告警" $ALERT_EMAIL
fi
```

### 3. 业务模式识别

从日志中可以看到典型的业务模式：
- **批量操作模式**: 连续的 SELECT → CREATE → ALTER → INSERT 操作
- **查询为主**: SELECT 操作占比较高
- **参数化查询**: 大部分查询使用参数（params_len > 0）

## 常见问题与解决方案

### 1. "invalid_api_key" 频繁出现
**现象**: 日志中出现多次 `invalid_api_key`
**原因**: 
- 客户端配置错误的 API Key
- 安全扫描或探测
**解决**:
- 检查客户端配置
- 如频率过高，考虑增加 IP 封禁机制

### 2. "db_ping_skipped_allow_start_without_db"
**现象**: 启动时跳过数据库连接检查
**原因**: 设置了 `ALLOW_START_WITHOUT_DB=true`
**影响**: 服务可以启动，但数据库操作会失败
**建议**: 生产环境稳定后可设为 false

### 3. 响应时间突增
**检查步骤**:
1. 查看慢查询日志: `jq 'select(.fields.duration_ms > 500)' dm-gateway-*.log`
2. 检查数据库连接池: 是否达到上限
3. 检查网络延迟: ping 数据库服务器
4. 检查数据库负载: 查看 DM8 性能指标

## 容量规划

基于当前运行数据：
- **QPS估算**: 约 20-30 请求/秒（峰值）
- **连接池建议**: 
  - 低负载（<50 QPS）: MAX_OPEN=10, MAX_IDLE=2
  - 中负载（50-200 QPS）: MAX_OPEN=20, MAX_IDLE=5
  - 高负载（>200 QPS）: MAX_OPEN=50, MAX_IDLE=10

## 安全加固建议

1. **定期轮换 API Key**
```bash
#!/bin/bash
# 每月执行一次密钥轮换
OLD_KEY=$(cat /etc/dm-gateway/keys/api.key)
NEW_KEY=$(openssl rand -hex 32)
echo $NEW_KEY > /etc/dm-gateway/keys/api.key.new
# 通知所有客户端更新密钥
# 给予 24 小时过渡期
# 然后切换到新密钥
mv /etc/dm-gateway/keys/api.key.new /etc/dm-gateway/keys/api.key
systemctl restart dm-gateway
```

2. **访问频率限制**
- 在 Nginx 层增加 rate limiting
- 监控单个 IP 的请求频率

3. **审计日志归档**
```bash
# 每日归档脚本
find /var/log/dm-gateway -name "*.log" -mtime +7 -exec gzip {} \;
find /var/log/dm-gateway -name "*.gz" -mtime +30 -delete
```

## 与其他系统集成

### Prometheus 监控指标
```yaml
# 建议的监控指标
- dm_gateway_request_total{status="success|failure"}
- dm_gateway_request_duration_ms{operation="select|insert|update|delete"}
- dm_gateway_db_connections_active
- dm_gateway_auth_failures_total
```

### ELK 日志解析
```json
{
  "mappings": {
    "properties": {
      "ts": { "type": "date" },
      "level": { "type": "keyword" },
      "msg": { "type": "keyword" },
      "fields.duration_ms": { "type": "long" },
      "fields.success": { "type": "boolean" },
      "fields.select": { "type": "boolean" },
      "fields.remote": { "type": "ip" }
    }
  }
}
```

## 版本升级流程

1. **升级前检查**
   - 备份当前配置和密钥
   - 记录当前版本信息
   - 检查升级说明

2. **灰度升级**
   ```bash
   # 如有多实例，先升级一个实例
   systemctl stop dm-gateway
   cp /opt/dm-gateway/dm-gateway-linux /opt/dm-gateway/dm-gateway-linux.backup
   cp dm-gateway-linux-new /opt/dm-gateway/dm-gateway-linux
   systemctl start dm-gateway
   # 观察 24 小时
   ```

3. **回滚方案**
   ```bash
   systemctl stop dm-gateway
   cp /opt/dm-gateway/dm-gateway-linux.backup /opt/dm-gateway/dm-gateway-linux
   systemctl start dm-gateway
   ```

## 内置监控功能

### 监控设计理念
本网关采用**轻量级内置监控**方案，通过日志输出运行指标，无需额外的监控接口或服务。

### 监控指标输出

#### 1. 系统信息（启动时输出）
```json
{
  "level":"info",
  "msg":"system_info",
  "go_version":"go1.22",
  "num_cpu":8,
  "arch":"amd64",
  "os":"linux"
}
```

#### 2. 运行统计（每5分钟输出）
```json
{
  "level":"info",
  "msg":"gateway_stats",
  "uptime_hours":2.5,           // 运行时长（小时）
  "total_requests":12345,       // 总请求数
  "failed_requests":5,          // 失败请求数
  "slow_requests":23,           // 慢请求数（>500ms）
  "goroutines":45,              // Goroutine 数量
  "memory_mb":52,               // 内存使用（MB）
  "gc_count":120,               // GC 次数
  "db_open":8,                  // 打开的数据库连接
  "db_idle":2,                  // 空闲连接
  "db_in_use":6,                // 使用中的连接
  "db_wait_count":0,            // 等待连接的次数
  "db_wait_duration_ms":0       // 等待连接的总时长
}
```

#### 3. 告警信息（异常时输出）
```json
{
  "level":"warn",
  "msg":"connection_pool_pressure",
  "wait_count":150,             // 等待次数
  "wait_duration_ms":5000,      // 等待总时长
  "open_connections":20,        // 当前连接数
  "max_open":20                 // 最大连接数
}
```

### 监控数据分析

#### 查看最新统计
```bash
grep "gateway_stats" dm-gateway-*.log | tail -1 | jq
```

#### 分析请求成功率
```bash
grep "gateway_stats" dm-gateway-*.log | tail -1 | \
  jq -r '"\(.fields.total_requests - .fields.failed_requests) / \(.fields.total_requests) * 100" | 
  tonumber | {success_rate: .}'
```

#### 监控内存趋势
```bash
grep "gateway_stats" dm-gateway-*.log | \
  jq -r '[.ts,.fields.memory_mb] | @csv' | \
  tail -10
```

#### 检查连接池压力
```bash
# 查看是否有连接池告警
grep "connection_pool_pressure" dm-gateway-*.log | tail -5

# 查看连接池使用趋势
grep "gateway_stats" dm-gateway-*.log | \
  jq -r '[.ts,.fields.db_open,.fields.db_in_use] | @csv'
```

### 监控指标说明

| 指标 | 含义 | 正常范围 | 告警阈值 |
|------|------|----------|----------|
| `uptime_hours` | 运行时长 | - | - |
| `total_requests` | 总请求数 | 递增 | - |
| `failed_requests` | 失败请求 | < 1% | > 5% |
| `slow_requests` | 慢请求(>500ms) | < 5% | > 10% |
| `goroutines` | 协程数 | 20-200 | > 1000 |
| `memory_mb` | 内存使用 | 30-200 | > 500 |
| `db_open` | 数据库连接 | 5-15 | = max_open |
| `db_wait_count` | 等待连接次数 | 0 | > 100/5min |

### 与监控系统集成

虽然是内置监控，但可以轻松集成到现有监控系统：

#### ELK Stack
```json
// Logstash 配置
filter {
  if [msg] == "gateway_stats" {
    mutate {
      add_tag => ["metrics"]
    }
  }
}
```

#### CloudWatch（AWS）
```bash
# 使用 CloudWatch Agent 收集
grep "gateway_stats" /var/log/dm-gateway/*.log | \
  aws cloudwatch put-metric-data \
    --namespace "DM-Gateway" \
    --metric-name "RequestCount" \
    --value ...
```

#### Prometheus（通过日志）
```yaml
# 使用 promtail + loki
- job_name: dm-gateway
  static_configs:
  - targets:
      - localhost
    labels:
      job: dm-gateway
      __path__: /var/log/dm-gateway/*.log
```

### 监控最佳实践

1. **设置日志轮转**
```bash
# /etc/logrotate.d/dm-gateway
/var/log/dm-gateway/*.log {
    daily
    rotate 30
    compress
    notifempty
    missingok
}
```

2. **配置告警脚本**
```bash
# crontab -e
*/5 * * * * /opt/dm-gateway/check_alerts.sh

# check_alerts.sh
#!/bin/bash
tail -n 1000 /var/log/dm-gateway/dm-gateway-$(date +%Y%m%d)*.log | \
  grep "connection_pool_pressure" && \
  echo "连接池压力告警" | mail -s "DM Gateway Alert" ops@example.com
```

3. **性能基线建立**
```bash
# 收集一天的统计数据
grep "gateway_stats" dm-gateway-*.log > stats.jsonl

# 计算平均值作为基线
jq -s '[.[] | .fields.memory_mb] | add/length' stats.jsonl  # 平均内存
jq -s '[.[] | .fields.goroutines] | add/length' stats.jsonl  # 平均协程数
```

## 联系方式

- 运维团队: ops@example.com
- 紧急联系: 13800138000
- 文档更新: 2024-09-13
