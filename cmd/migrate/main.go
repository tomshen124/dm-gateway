package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"dm"
	// 注意：实际使用时需要导入正确的迁移包
	// "your-module/migrations"
	
	// 暂时注释掉，因为DM数据库有自己的驱动
	// _ "github.com/go-sql-driver/mysql"
)

func main() {
	// 定义命令行参数
	var (
		up      = flag.Bool("up", false, "执行所有未应用的迁移")
		down    = flag.Bool("down", false, "回滚最后一个迁移")
		reset   = flag.Bool("reset", false, "回滚所有迁移")
		fresh   = flag.Bool("fresh", false, "重置并重新执行所有迁移")
		status  = flag.Bool("status", false, "查看迁移状态")
		version = flag.Bool("version", false, "查看版本信息")
		to      = flag.String("to", "", "迁移/回滚到指定版本")
		
		// 数据库连接参数
		dbHost     = flag.String("host", getEnv("DB_HOST", "localhost"), "数据库主机")
		dbPort     = flag.Int("port", getEnvInt("DB_PORT", 3306), "数据库端口")
		dbUser     = flag.String("user", getEnv("DB_USER", "root"), "数据库用户")
		dbPassword = flag.String("password", getEnv("DB_PASSWORD", ""), "数据库密码")
		dbName     = flag.String("database", getEnv("DB_NAME", "gateway"), "数据库名称")
	)
	
	flag.Parse()
	
	// 显示版本信息
	if *version {
		fmt.Println("DM Gateway Migration Tool")
		fmt.Printf("Version: %s\n", getEnv("VERSION", "dev"))
		fmt.Printf("Commit: %s\n", getEnv("COMMIT", "unknown"))
		fmt.Printf("Date: %s\n", getEnv("DATE", time.Now().Format(time.RFC3339)))
		os.Exit(0)
	}
	
	// 检查是否指定了操作
	if !*up && !*down && !*reset && !*fresh && !*status && *to == "" {
		fmt.Println("DM Gateway 数据库迁移工具")
		fmt.Println("\n用法:")
		fmt.Println("  dm-migrate [选项]")
		fmt.Println("\n选项:")
		fmt.Println("  -up          执行所有未应用的迁移")
		fmt.Println("  -down        回滚最后一个迁移")
		fmt.Println("  -reset       回滚所有迁移")
		fmt.Println("  -fresh       重置并重新执行所有迁移")
		fmt.Println("  -status      查看迁移状态")
		fmt.Println("  -to VERSION  迁移/回滚到指定版本")
		fmt.Println("\n数据库连接:")
		fmt.Println("  -host        数据库主机 (默认: localhost)")
		fmt.Println("  -port        数据库端口 (默认: 3306)")
		fmt.Println("  -user        数据库用户 (默认: root)")
		fmt.Println("  -password    数据库密码")
		fmt.Println("  -database    数据库名称 (默认: gateway)")
		fmt.Println("\n示例:")
		fmt.Println("  dm-migrate -up                        # 执行所有迁移")
		fmt.Println("  dm-migrate -status                    # 查看状态")
		fmt.Println("  dm-migrate -down                      # 回滚最后一个")
		fmt.Println("  dm-migrate -to 20240116120000        # 迁移到指定版本")
		os.Exit(0)
	}
	
	// 连接数据库
	db, err := connectDB(*dbHost, *dbPort, *dbUser, *dbPassword, *dbName)
	if err != nil {
		log.Fatalf("连接数据库失败: %v", err)
	}
	defer db.Close()
	
	// 创建迁移器
	migrator := dm.NewMigrator(db)
	
	// 注册所有迁移
	// TODO: 需要根据实际项目结构注册迁移
	// migrations.RegisterMigrations(migrator)
	
	// 暂时跳过验证，因为没有注册迁移
	// if err := migrator.Validate(); err != nil {
	//	log.Fatalf("迁移验证失败: %v", err)
	// }
	
	// 执行指定的操作
	switch {
	case *up:
		fmt.Println("开始执行迁移...")
		if err := migrator.Up(); err != nil {
			log.Fatalf("执行迁移失败: %v", err)
		}
		fmt.Println("✅ 迁移执行成功")
		
	case *down:
		fmt.Println("开始回滚最后一个迁移...")
		if err := migrator.Down(); err != nil {
			log.Fatalf("回滚失败: %v", err)
		}
		fmt.Println("✅ 回滚成功")
		
	case *reset:
		fmt.Println("⚠️  警告: 即将回滚所有迁移！")
		if !confirm("确定要继续吗？") {
			fmt.Println("操作已取消")
			os.Exit(0)
		}
		if err := migrator.Reset(); err != nil {
			log.Fatalf("重置失败: %v", err)
		}
		fmt.Println("✅ 所有迁移已回滚")
		
	case *fresh:
		fmt.Println("⚠️  警告: 即将重置并重新执行所有迁移！")
		if !confirm("确定要继续吗？") {
			fmt.Println("操作已取消")
			os.Exit(0)
		}
		if err := migrator.Fresh(); err != nil {
			log.Fatalf("重建失败: %v", err)
		}
		fmt.Println("✅ 数据库重建成功")
		
	case *status:
		fmt.Println("数据库迁移状态:")
		fmt.Println("=" + strings.Repeat("=", 79))
		statuses, err := migrator.Status()
		if err != nil {
			log.Fatalf("获取状态失败: %v", err)
		}
		
		fmt.Printf("%-20s %-40s %-18s\n", "版本", "名称", "状态")
		fmt.Println("-" + strings.Repeat("-", 79))
		
		for _, s := range statuses {
			statusStr := "❌ 待应用"
			if s.Applied {
				if s.AppliedAt != nil {
					statusStr = fmt.Sprintf("✅ %s", s.AppliedAt.Format("2006-01-02 15:04"))
				} else {
					statusStr = "✅ 已应用"
				}
			}
			fmt.Printf("%-20s %-40s %-18s\n", s.Version, truncate(s.Name, 40), statusStr)
		}
		fmt.Println("=" + strings.Repeat("=", 79))
		
		// 统计信息
		applied := 0
		pending := 0
		for _, s := range statuses {
			if s.Applied {
				applied++
			} else {
				pending++
			}
		}
		fmt.Printf("\n总计: %d 个迁移 (已应用: %d, 待应用: %d)\n", len(statuses), applied, pending)
		
	case *to != "":
		// 判断是升级还是回滚
		statuses, err := migrator.Status()
		if err != nil {
			log.Fatalf("获取状态失败: %v", err)
		}
		
		isUpgrade := true
		for _, s := range statuses {
			if s.Version == *to && s.Applied {
				isUpgrade = false
				break
			}
		}
		
		if isUpgrade {
			fmt.Printf("开始迁移到版本 %s...\n", *to)
			if err := migrator.UpTo(*to); err != nil {
				log.Fatalf("迁移失败: %v", err)
			}
			fmt.Println("✅ 迁移成功")
		} else {
			fmt.Printf("开始回滚到版本 %s...\n", *to)
			if err := migrator.DownTo(*to); err != nil {
				log.Fatalf("回滚失败: %v", err)
			}
			fmt.Println("✅ 回滚成功")
		}
	}
	
	// 如果不是查看状态，显示当前状态摘要
	if !*status {
		fmt.Println("\n当前状态:")
		statuses, _ := migrator.Status()
		applied := 0
		for _, s := range statuses {
			if s.Applied {
				applied++
			}
		}
		fmt.Printf("已应用 %d/%d 个迁移\n", applied, len(statuses))
	}
}

// connectDB 连接数据库
func connectDB(host string, port int, user, password, dbname string) (*sql.DB, error) {
	// 构建DSN - 使用DM数据库的连接方式
	// TODO: 这里需要根据实际的DM驱动调整连接字符串格式
	dsn := fmt.Sprintf("dm://%s:%s@%s:%d/%s",
		user, password, host, port, dbname)
	
	// 连接数据库
	db, err := sql.Open("dm", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	
	// 测试连接
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	
	// 设置连接池
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)
	
	return db, nil
}

// confirm 确认操作
func confirm(prompt string) bool {
	fmt.Printf("%s (y/N): ", prompt)
	var response string
	fmt.Scanln(&response)
	return strings.ToLower(response) == "y" || strings.ToLower(response) == "yes"
}

// truncate 截断字符串
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// getEnv 获取环境变量
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvInt 获取整数环境变量
func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultValue
}