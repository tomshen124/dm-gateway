package dm

import (
	"database/sql"
	"fmt"
	"log"
	"sort"
	"time"
)

// Migration 数据库迁移接口
type Migration interface {
	Version() string      // 版本号，格式: YYYYMMDDHHMMSS
	Name() string         // 迁移名称
	Up(*sql.Tx) error     // 升级操作
	Down(*sql.Tx) error   // 回滚操作
}

// MigrationRecord 迁移记录
type MigrationRecord struct {
	Version     string    `db:"version"`
	Name        string    `db:"name"`
	AppliedAt   time.Time `db:"applied_at"`
	ExecutionTime int64   `db:"execution_time_ms"`
	Success     bool      `db:"success"`
	ErrorMsg    string    `db:"error_msg"`
}

// Migrator 数据库迁移器
type Migrator struct {
	db         *sql.DB
	migrations []Migration
	tableName  string
}

// NewMigrator 创建迁移器
func NewMigrator(db *sql.DB) *Migrator {
	return &Migrator{
		db:         db,
		migrations: []Migration{},
		tableName:  "gateway_schema_migrations",
	}
}

// Register 注册迁移
func (m *Migrator) Register(migration Migration) {
	m.migrations = append(m.migrations, migration)
}

// createMigrationTable 创建迁移记录表
func (m *Migrator) createMigrationTable() error {
	query := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s (
			version VARCHAR(14) PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			execution_time_ms BIGINT,
			success BOOLEAN DEFAULT TRUE,
			error_msg TEXT,
			INDEX idx_applied_at (applied_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='数据库迁移版本记录表'
	`, m.tableName)
	
	_, err := m.db.Exec(query)
	return err
}

// getAppliedMigrations 获取已应用的迁移版本
func (m *Migrator) getAppliedMigrations() (map[string]bool, error) {
	query := fmt.Sprintf("SELECT version FROM %s WHERE success = TRUE", m.tableName)
	rows, err := m.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	applied := make(map[string]bool)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		applied[version] = true
	}
	
	return applied, nil
}

// recordMigration 记录迁移执行结果
func (m *Migrator) recordMigration(version, name string, startTime time.Time, err error) error {
	executionTime := time.Since(startTime).Milliseconds()
	success := err == nil
	errorMsg := ""
	if err != nil {
		errorMsg = err.Error()
	}
	
	query := fmt.Sprintf(`
		INSERT INTO %s (version, name, execution_time_ms, success, error_msg)
		VALUES (?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			applied_at = NOW(),
			execution_time_ms = VALUES(execution_time_ms),
			success = VALUES(success),
			error_msg = VALUES(error_msg)
	`, m.tableName)
	
	_, execErr := m.db.Exec(query, version, name, executionTime, success, errorMsg)
	return execErr
}

// removeMigrationRecord 删除迁移记录（用于回滚）
func (m *Migrator) removeMigrationRecord(version string) error {
	query := fmt.Sprintf("DELETE FROM %s WHERE version = ?", m.tableName)
	_, err := m.db.Exec(query, version)
	return err
}

// sortMigrations 按版本号排序迁移
func (m *Migrator) sortMigrations() {
	sort.Slice(m.migrations, func(i, j int) bool {
		return m.migrations[i].Version() < m.migrations[j].Version()
	})
}

// Up 执行所有未应用的迁移
func (m *Migrator) Up() error {
	// 确保迁移表存在
	if err := m.createMigrationTable(); err != nil {
		return fmt.Errorf("创建迁移表失败: %w", err)
	}
	
	// 获取已应用的迁移
	applied, err := m.getAppliedMigrations()
	if err != nil {
		return fmt.Errorf("获取已应用迁移失败: %w", err)
	}
	
	// 按版本号排序
	m.sortMigrations()
	
	// 执行未应用的迁移
	for _, migration := range m.migrations {
		version := migration.Version()
		if applied[version] {
			continue
		}
		
		log.Printf("开始执行迁移: %s - %s", version, migration.Name())
		startTime := time.Now()
		
		// 使用事务执行迁移
		tx, err := m.db.Begin()
		if err != nil {
			return fmt.Errorf("开始事务失败: %w", err)
		}
		
		// 执行升级操作
		if err := migration.Up(tx); err != nil {
			tx.Rollback()
			// 记录失败的迁移
			m.recordMigration(version, migration.Name(), startTime, err)
			return fmt.Errorf("执行迁移 %s 失败: %w", version, err)
		}
		
		// 提交事务
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交事务失败: %w", err)
		}
		
		// 记录成功的迁移
		if err := m.recordMigration(version, migration.Name(), startTime, nil); err != nil {
			return fmt.Errorf("记录迁移失败: %w", err)
		}
		
		log.Printf("迁移成功: %s (耗时: %v)", version, time.Since(startTime))
	}
	
	log.Println("所有迁移执行完成")
	return nil
}

// UpTo 执行到指定版本的迁移
func (m *Migrator) UpTo(targetVersion string) error {
	// 确保迁移表存在
	if err := m.createMigrationTable(); err != nil {
		return fmt.Errorf("创建迁移表失败: %w", err)
	}
	
	// 获取已应用的迁移
	applied, err := m.getAppliedMigrations()
	if err != nil {
		return fmt.Errorf("获取已应用迁移失败: %w", err)
	}
	
	// 按版本号排序
	m.sortMigrations()
	
	// 执行到目标版本
	for _, migration := range m.migrations {
		version := migration.Version()
		if version > targetVersion {
			break
		}
		
		if applied[version] {
			continue
		}
		
		log.Printf("开始执行迁移: %s - %s", version, migration.Name())
		startTime := time.Now()
		
		tx, err := m.db.Begin()
		if err != nil {
			return fmt.Errorf("开始事务失败: %w", err)
		}
		
		if err := migration.Up(tx); err != nil {
			tx.Rollback()
			m.recordMigration(version, migration.Name(), startTime, err)
			return fmt.Errorf("执行迁移 %s 失败: %w", version, err)
		}
		
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交事务失败: %w", err)
		}
		
		if err := m.recordMigration(version, migration.Name(), startTime, nil); err != nil {
			return fmt.Errorf("记录迁移失败: %w", err)
		}
		
		log.Printf("迁移成功: %s (耗时: %v)", version, time.Since(startTime))
	}
	
	return nil
}

// Down 回滚最后一个迁移
func (m *Migrator) Down() error {
	// 获取已应用的迁移
	applied, err := m.getAppliedMigrations()
	if err != nil {
		return fmt.Errorf("获取已应用迁移失败: %w", err)
	}
	
	// 按版本号逆序排序
	m.sortMigrations()
	
	// 找到最后一个已应用的迁移
	for i := len(m.migrations) - 1; i >= 0; i-- {
		migration := m.migrations[i]
		version := migration.Version()
		
		if !applied[version] {
			continue
		}
		
		log.Printf("开始回滚迁移: %s - %s", version, migration.Name())
		startTime := time.Now()
		
		// 使用事务执行回滚
		tx, err := m.db.Begin()
		if err != nil {
			return fmt.Errorf("开始事务失败: %w", err)
		}
		
		// 执行回滚操作
		if err := migration.Down(tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("回滚迁移 %s 失败: %w", version, err)
		}
		
		// 提交事务
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交事务失败: %w", err)
		}
		
		// 删除迁移记录
		if err := m.removeMigrationRecord(version); err != nil {
			return fmt.Errorf("删除迁移记录失败: %w", err)
		}
		
		log.Printf("回滚成功: %s (耗时: %v)", version, time.Since(startTime))
		return nil
	}
	
	return fmt.Errorf("没有可回滚的迁移")
}

// DownTo 回滚到指定版本
func (m *Migrator) DownTo(targetVersion string) error {
	// 获取已应用的迁移
	applied, err := m.getAppliedMigrations()
	if err != nil {
		return fmt.Errorf("获取已应用迁移失败: %w", err)
	}
	
	// 按版本号逆序排序
	m.sortMigrations()
	
	// 回滚到目标版本
	for i := len(m.migrations) - 1; i >= 0; i-- {
		migration := m.migrations[i]
		version := migration.Version()
		
		if version <= targetVersion {
			break
		}
		
		if !applied[version] {
			continue
		}
		
		log.Printf("开始回滚迁移: %s - %s", version, migration.Name())
		startTime := time.Now()
		
		tx, err := m.db.Begin()
		if err != nil {
			return fmt.Errorf("开始事务失败: %w", err)
		}
		
		if err := migration.Down(tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("回滚迁移 %s 失败: %w", version, err)
		}
		
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交事务失败: %w", err)
		}
		
		if err := m.removeMigrationRecord(version); err != nil {
			return fmt.Errorf("删除迁移记录失败: %w", err)
		}
		
		log.Printf("回滚成功: %s (耗时: %v)", version, time.Since(startTime))
	}
	
	return nil
}

// Reset 回滚所有迁移
func (m *Migrator) Reset() error {
	// 获取已应用的迁移
	applied, err := m.getAppliedMigrations()
	if err != nil {
		return fmt.Errorf("获取已应用迁移失败: %w", err)
	}
	
	// 按版本号逆序排序
	m.sortMigrations()
	
	// 回滚所有已应用的迁移
	for i := len(m.migrations) - 1; i >= 0; i-- {
		migration := m.migrations[i]
		version := migration.Version()
		
		if !applied[version] {
			continue
		}
		
		log.Printf("开始回滚迁移: %s - %s", version, migration.Name())
		startTime := time.Now()
		
		tx, err := m.db.Begin()
		if err != nil {
			return fmt.Errorf("开始事务失败: %w", err)
		}
		
		if err := migration.Down(tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("回滚迁移 %s 失败: %w", version, err)
		}
		
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交事务失败: %w", err)
		}
		
		if err := m.removeMigrationRecord(version); err != nil {
			return fmt.Errorf("删除迁移记录失败: %w", err)
		}
		
		log.Printf("回滚成功: %s (耗时: %v)", version, time.Since(startTime))
	}
	
	log.Println("所有迁移已回滚")
	return nil
}

// Fresh 重置并重新执行所有迁移
func (m *Migrator) Fresh() error {
	log.Println("开始重置数据库...")
	if err := m.Reset(); err != nil {
		return err
	}
	
	log.Println("开始重新执行迁移...")
	return m.Up()
}

// Status 获取迁移状态
func (m *Migrator) Status() ([]MigrationStatus, error) {
	// 获取已应用的迁移
	applied, err := m.getAppliedMigrations()
	if err != nil {
		return nil, fmt.Errorf("获取已应用迁移失败: %w", err)
	}
	
	// 按版本号排序
	m.sortMigrations()
	
	// 生成状态列表
	statuses := make([]MigrationStatus, 0, len(m.migrations))
	for _, migration := range m.migrations {
		version := migration.Version()
		status := MigrationStatus{
			Version: version,
			Name:    migration.Name(),
			Applied: applied[version],
		}
		
		// 获取应用时间
		if status.Applied {
			var appliedAt time.Time
			query := fmt.Sprintf("SELECT applied_at FROM %s WHERE version = ?", m.tableName)
			err := m.db.QueryRow(query, version).Scan(&appliedAt)
			if err == nil {
				status.AppliedAt = &appliedAt
			}
		}
		
		statuses = append(statuses, status)
	}
	
	return statuses, nil
}

// MigrationStatus 迁移状态
type MigrationStatus struct {
	Version   string     `json:"version"`
	Name      string     `json:"name"`
	Applied   bool       `json:"applied"`
	AppliedAt *time.Time `json:"applied_at,omitempty"`
}

// Validate 验证所有迁移
func (m *Migrator) Validate() error {
	versions := make(map[string]bool)
	
	for _, migration := range m.migrations {
		version := migration.Version()
		
		// 检查版本号格式
		if len(version) != 14 {
			return fmt.Errorf("迁移 %s 版本号格式错误，应为14位数字(YYYYMMDDHHMMSS)", migration.Name())
		}
		
		// 检查版本号重复
		if versions[version] {
			return fmt.Errorf("发现重复的迁移版本号: %s", version)
		}
		versions[version] = true
		
		// 检查迁移名称
		if migration.Name() == "" {
			return fmt.Errorf("迁移 %s 缺少名称", version)
		}
	}
	
	return nil
}

// AutoMigrate 自动执行迁移（程序启动时调用）
func (m *Migrator) AutoMigrate() error {
	log.Println("开始自动数据库迁移...")
	
	// 验证迁移
	if err := m.Validate(); err != nil {
		return fmt.Errorf("迁移验证失败: %w", err)
	}
	
	// 执行迁移
	if err := m.Up(); err != nil {
		return fmt.Errorf("自动迁移失败: %w", err)
	}
	
	// 打印状态
	statuses, err := m.Status()
	if err != nil {
		return fmt.Errorf("获取迁移状态失败: %w", err)
	}
	
	log.Println("当前迁移状态:")
	for _, status := range statuses {
		appliedStr := "待应用"
		if status.Applied {
			appliedStr = fmt.Sprintf("已应用于 %s", status.AppliedAt.Format("2006-01-02 15:04:05"))
		}
		log.Printf("  %s - %s [%s]", status.Version, status.Name, appliedStr)
	}
	
	return nil
}