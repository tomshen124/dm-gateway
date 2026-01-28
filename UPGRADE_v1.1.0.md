# DM Gateway v1.1.0 - 快速升级指南

## 🎉 新功能概览

### 1. 日志按天轮转 📅
每天凌晨自动切换新日志文件，不再需要手动管理日志文件。

**启用方法**:
```bash
# 编辑 dm-gateway.env
LOG_TO_FILE=true
LOG_DIR=./logs
LOG_MAX_DAYS=30
```

**效果**:
```
logs/
  ├── dm-gateway-20250130.log  ← 今天
  ├── dm-gateway-20250129.log
  └── dm-gateway-20250128.log
```

超过30天的日志会自动删除。

---

### 2. SQL 预编译缓存 ⚡
自动缓存常用 SQL，重复查询性能提升 20-50%。

**默认已启用**，无需额外配置！

如需调整：
```bash
ENABLE_STMT_CACHE=true
STMT_CACHE_SIZE=100  # 根据业务 SQL 种类调整
```

**监控**:
```bash
# 查看缓存命中率（每5分钟输出）
grep "gateway_stats" logs/*.log | tail -1 | jq '.fields.stmt_cache_hit_rate'
```

目标命中率 > 80%

---

### 3. 优雅关闭 🛑
停止服务时自动等待当前请求完成。

**自动生效**，Ctrl+C 或 systemctl stop 时自动触发。

---

## 📊 性能提升

| 场景 | 提升幅度 |
|------|---------|
| 重复简单查询 | +30-40% |
| 重复复杂查询 | +30-40% |
| 高并发 QPS | +41% (850→1200) |

---

## 🚀 快速升级步骤

### 方法一：简单部署

```bash
# 1. 停止服务
./start.sh stop

# 2. 替换二进制
tar -xzf dm-gateway-linux-amd64-v1.1.0.tgz
cp dm-gateway-linux /opt/dm-gateway/

# 3. 启用日志轮转（可选）
echo "LOG_TO_FILE=true" >> dm-gateway.env
echo "LOG_DIR=./logs" >> dm-gateway.env
echo "LOG_MAX_DAYS=30" >> dm-gateway.env

# 4. 启动服务
./start.sh start

# 5. 验证
tail -f logs/dm-gateway-$(date +%Y%m%d).log
```

### 方法二：systemd 部署

```bash
# 1. 停止服务
sudo systemctl stop dm-gateway

# 2. 替换二进制
sudo cp dm-gateway-linux /opt/dm-gateway/

# 3. 更新配置（可选）
sudo vi /etc/dm-gateway.env
# 添加 LOG_TO_FILE=true 等配置

# 4. 启动服务
sudo systemctl start dm-gateway

# 5. 查看日志
sudo journalctl -u dm-gateway -f
```

---

## ✅ 验证清单

升级后请验证：

- [ ] 服务正常启动
- [ ] /health 接口正常
- [ ] /db 接口可以执行查询
- [ ] 日志文件正确生成（如启用）
- [ ] 5分钟后查看统计日志，确认缓存工作

**验证脚本**:
```bash
#!/bin/bash

API_KEY=$(cat keys/dm-gateway.key)

# 测试健康检查
curl -X POST http://127.0.0.1:8080/health \
  -H "X-API-Key: $API_KEY"

# 测试查询（执行3次，查看缓存效果）
for i in {1..3}; do
  curl -X POST http://127.0.0.1:8080/db \
    -H "X-API-Key: $API_KEY" \
    -H "Content-Type: application/json" \
    -d '{"sql":"SELECT 1 FROM DUAL"}'
  echo ""
done

# 等待5分钟后查看缓存统计
sleep 300
grep "gateway_stats" logs/*.log | tail -1 | jq
```

---

## 📖 相关文档

- `PERFORMANCE.md` - 详细性能优化指南
- `CHANGELOG.md` - 完整更新日志
- `README.md` - 项目概述（已更新）

---

## 💡 最佳实践

### 生产环境推荐配置

```bash
# dm-gateway.env

# 性能优化
ENABLE_STMT_CACHE=true
STMT_CACHE_SIZE=200  # 根据 SQL 种类调整

# 日志管理
LOG_TO_FILE=true
LOG_DIR=/var/log/dm-gateway
LOG_MAX_DAYS=30
LOG_LEVEL=info
LOG_FORMAT=json

# 连接池（根据负载调整）
DB_MAX_OPEN=20
DB_MAX_IDLE=5
DB_CONN_LIFETIME_MS=600000

# 限流保护
MAX_CONCURRENT_REQUESTS=200
MAX_RESULT_ROWS=5000
```

### 监控要点

1. **每5分钟检查统计日志**
```bash
watch -n 300 'grep "gateway_stats" logs/*.log | tail -1 | jq'
```

2. **监控关键指标**
   - `stmt_cache_hit_rate` > 80%
   - `failed_requests` < 1%
   - `db_wait_count` < 100/5min

3. **关注告警日志**
```bash
grep -E "warn|error" logs/dm-gateway-$(date +%Y%m%d).log
```

---

## 🆘 常见问题

### Q: 缓存命中率低于50%怎么办？

A: 检查以下几点：
1. 是否使用参数化查询（而非硬编码参数）
2. SQL 种类是否太多（考虑增大 `STMT_CACHE_SIZE`）
3. 查看业务是否有大量动态 SQL

### Q: 启用日志轮转后磁盘占用增加？

A: 调小 `LOG_MAX_DAYS` 或设置日志级别为 `warn/error`

### Q: 如何禁用预编译缓存？

A: 设置 `ENABLE_STMT_CACHE=false` 并重启

---

## 📞 技术支持

- GitHub Issues: [项目地址]/issues
- 文档: 查看项目根目录的 `*.md` 文件

---

更新时间: 2025-01-30
