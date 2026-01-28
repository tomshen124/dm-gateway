# 数据库迁移系统使用说明

## 概述

本系统实现了自动化的数据库迁移机制，在程序启动或更新时自动处理表结构变更，无需手动导入SQL文件。

## 核心功能

### 1. 自动迁移
- 程序启动时自动检测并执行未应用的迁移
- 记录每次迁移的执行状态和时间
- 支持迁移失败后的错误处理

### 2. 版本控制
- 每个迁移都有唯一的版本号（格式：YYYYMMDDHHMMSS）
- 按版本号顺序执行迁移
- 自动跟踪已应用的迁移

### 3. 回滚机制
- 支持回滚最后一个迁移
- 支持回滚到指定版本
- 支持重置所有迁移

## 使用方法

### 1. 创建新的迁移

创建新文件 `migrations/003_your_migration.go`：

```go
package migrations

import "database/sql"

type Migration003YourMigration struct{}

func (m *Migration003YourMigration) Version() string {
    return "20240117100000" // 使用当前时间
}

func (m *Migration003YourMigration) Name() string {
    return "your_migration_description"
}

func (m *Migration003YourMigration) Up(tx *sql.Tx) error {
    // 升级操作：创建表、添加字段等
    _, err := tx.Exec(`ALTER TABLE gateway_operation_log ADD COLUMN new_field VARCHAR(100)`)
    return err
}

func (m *Migration003YourMigration) Down(tx *sql.Tx) error {
    // 回滚操作：删除表、删除字段等
    _, err := tx.Exec(`ALTER TABLE gateway_operation_log DROP COLUMN new_field`)
    return err
}
```

### 2. 注册迁移

在 `migrations/001_create_operation_log_tables.go` 文件的 `RegisterMigrations` 函数中注册：

```go
func RegisterMigrations(migrator *dm.Migrator) {
    migrator.Register(&Migration001CreateOperationLogTables{})
    migrator.Register(&Migration002AddPartitionsAndProcedures{})
    migrator.Register(&Migration003YourMigration{}) // 添加新迁移
}
```

### 3. 环境变量配置

```bash
# 数据库连接配置（对应 init_database.go 的默认读取逻辑）
export DB_HOST=127.0.0.1
export DB_PORT=5237
export DB_USER=SYSDBA
export DB_PASSWORD=SYSDBA
export DB_NAME=DAMENG

# 自动迁移开关
export DB_AUTO_MIGRATE=true  # 生产环境可设为false，手动控制迁移
```

### 4. 手动执行迁移（可选）

如果需要手动控制迁移，可以创建迁移工具：

```go
package main

import (
    "flag"
    "dm"
    "dm/migrations"
)

func main() {
    var (
        up    = flag.Bool("up", false, "执行所有未应用的迁移")
        down  = flag.Bool("down", false, "回滚最后一个迁移")
        reset = flag.Bool("reset", false, "回滚所有迁移")
        fresh = flag.Bool("fresh", false, "重置并重新执行所有迁移")
        status = flag.Bool("status", false, "查看迁移状态")
    )
    flag.Parse()
    
    db := InitDatabase(LoadDatabaseConfig())
    migrator := dm.NewMigrator(db)
    migrations.RegisterMigrations(migrator)
    
    if *up {
        migrator.Up()
    } else if *down {
        migrator.Down()
    } else if *reset {
        migrator.Reset()
    } else if *fresh {
        migrator.Fresh()
    } else if *status {
        statuses, _ := migrator.Status()
        // 打印状态
    }
}
```

## 迁移表结构

系统会自动创建 `gateway_schema_migrations` 表来记录迁移历史：

| 字段 | 说明 |
|-----|------|
| version | 迁移版本号 |
| name | 迁移名称 |
| applied_at | 应用时间 |
| execution_time_ms | 执行耗时 |
| success | 是否成功 |
| error_msg | 错误信息 |

## 最佳实践

1. **版本号命名**：使用时间戳格式 YYYYMMDDHHMMSS
2. **事务安全**：所有迁移在事务中执行，失败自动回滚
3. **幂等性**：使用 `IF NOT EXISTS` 和 `IF EXISTS` 确保可重复执行
4. **向前兼容**：新迁移不应破坏现有功能
5. **测试环境**：先在测试环境验证迁移
6. **备份数据**：生产环境迁移前务必备份

## 生产环境部署流程

1. **测试环境验证**
   ```bash
   # 测试环境执行迁移
   DB_AUTO_MIGRATE=true ./gateway
   ```

2. **生产环境备份**
   - 启动迁移前请使用 DM 官方备份工具（如 `dmrman`、`dexp` 等）做好全量备份

3. **生产环境迁移**
   ```bash
   # 方式1：自动迁移
   DB_AUTO_MIGRATE=true ./gateway
   
   # 方式2：手动迁移
   ./migrate -up
   ```

4. **验证迁移结果**
   ```bash
   ./migrate -status
   ```

## 故障恢复

如果迁移失败：

1. 检查错误日志
2. 修复问题
3. 如需回滚：`./migrate -down`
4. 重新执行迁移

## 优势

- ✅ **自动化**：无需手动执行SQL
- ✅ **版本控制**：清晰的迁移历史
- ✅ **事务安全**：失败自动回滚
- ✅ **可追溯**：记录所有迁移操作
- ✅ **灵活控制**：支持自动和手动模式
