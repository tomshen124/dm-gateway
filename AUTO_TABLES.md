# DM Gateway 自动建表功能

## 概述

DM Gateway 支持在启动时自动检查并创建必要的系统表（如操作日志表），无需手动执行SQL脚本。

## 使用方法

### 1. 通过环境变量控制

在 `.env` 文件或环境变量中设置：

```bash
# 启用自动建表（默认值）
DB_AUTO_CREATE_TABLES=true

# 禁用自动建表
DB_AUTO_CREATE_TABLES=false
```

### 2. 生产环境配置

编辑 `dm-gateway.env` 文件（示例）：

```bash
DM_HOST=<db-host>
DM_PORT=5237
DM_USER=<db-user>
DM_PASSWORD=<db-password>
DM_DATABASE=<db-name>

# 首次部署建议保持自动建表开启
DB_AUTO_CREATE_TABLES=true
```

### 3. 程序行为

启动时会自动：
1. 检查表是否存在
2. 创建不存在的表
3. 跳过已存在的表
4. 建表失败不影响服务启动

启动日志示例：
```
检查并初始化数据库表...
→ 表 gateway_operation_log 已存在
✓ 表 gateway_connection_pool 创建成功
✓ 表 gateway_sql_statistics 创建成功
→ 表 gateway_active_sessions 已存在
```

## 自动创建的表

| 表名 | 用途 |
|-----|------|
| gateway_operation_log | 操作日志记录 |
| gateway_connection_pool | 连接池监控 |
| gateway_sql_statistics | SQL执行统计 |
| gateway_active_sessions | 活动会话管理 |

## 最佳实践

1. **首次部署**：保持 `DB_AUTO_CREATE_TABLES=true`
2. **稳定运行后**：可设为 `false` 提升启动速度
3. **版本升级**：有新表时临时设为 `true`

## 与现有系统的集成

此功能完全基于现有的环境变量系统，无需修改配置方式：
- 继续使用 `.env` 文件
- 通过 `os.Getenv()` 读取配置
- 与现有代码完全兼容
