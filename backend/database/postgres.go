package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"appdeck/config"
	"appdeck/ent"
	"appdeck/ent/admin"
	"appdeck/ent/billingplan"
	"appdeck/ent/category"
	"appdeck/ent/planset"
	"appdeck/ent/systemconfig"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	entmigrate "entgo.io/ent/dialect/sql/schema"
	"golang.org/x/crypto/bcrypt"

	_ "github.com/jackc/pgx/v5/stdlib"
)

var DB *ent.Client

// SQLDB is the raw *sql.DB behind DB, for the handful of ad-hoc aggregate
// reporting queries (SUM/COUNT DISTINCT) that don't fit ent's query builder.
var SQLDB *sql.DB

func dsn(cfg *config.DatabaseConfig, dbname string) string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host, cfg.Port, cfg.User, cfg.Password, dbname, cfg.SSLMode)
}

// ensureDatabase 确保数据库存在，不存在则自动创建
func ensureDatabase(cfg *config.DatabaseConfig) error {
	// Connect to the default "postgres" maintenance DB to check/create ours.
	db, err := sql.Open("pgx", dsn(cfg, "postgres"))
	if err != nil {
		return fmt.Errorf("failed to connect to Postgres server: %w", err)
	}
	defer db.Close()

	var exists bool
	if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)", cfg.DBName).Scan(&exists); err != nil {
		return fmt.Errorf("failed to check database existence: %w", err)
	}
	if exists {
		log.Printf("数据库 '%s' 已确认存在", cfg.DBName)
		return nil
	}

	// CREATE DATABASE doesn't support parameter binding for the identifier;
	// cfg.DBName comes from our own trusted config, not user input.
	if _, err := db.Exec(fmt.Sprintf(`CREATE DATABASE "%s"`, cfg.DBName)); err != nil {
		return fmt.Errorf("failed to create database %s: %w", cfg.DBName, err)
	}

	log.Printf("数据库 '%s' 已创建", cfg.DBName)
	return nil
}

// InitPostgres 初始化 PostgreSQL 连接
func InitPostgres(cfg *config.DatabaseConfig) error {
	if err := ensureDatabase(cfg); err != nil {
		return err
	}

	sqlDB, err := sql.Open("pgx", dsn(cfg, cfg.DBName))
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Hour)

	drv := entsql.OpenDB(dialect.Postgres, sqlDB)
	DB = ent.NewClient(ent.Driver(drv))
	SQLDB = sqlDB

	log.Println("PostgreSQL 数据库连接成功")
	return nil
}

// AutoMigrate 自动迁移表结构（开发环境使用）
func AutoMigrate() error {
	ctx := context.Background()

	// Mirrors the GORM setup's DisableForeignKeyConstraintWhenMigrating:
	// several FK-shaped fields (RechargeOrder/BalanceLog/SessionAppLog/etc.)
	// are intentionally not enforced at the DB level.
	if err := DB.Schema.Create(ctx, entmigrate.WithForeignKeys(false)); err != nil {
		return err
	}

	if err := seedDefaultAdmin(ctx); err != nil {
		log.Printf("Failed to seed default admin: %v", err)
		return err
	}
	if err := seedDefaultCategories(ctx); err != nil {
		log.Printf("Failed to seed default categories: %v", err)
		return err
	}
	if err := seedDefaultSystemConfig(ctx); err != nil {
		log.Printf("Failed to seed default system config: %v", err)
		return err
	}
	if err := seedDefaultPlanSet(ctx); err != nil {
		log.Printf("Failed to seed default plan set: %v", err)
		return err
	}

	return nil
}

// seedDefaultAdmin 创建默认管理员账号
func seedDefaultAdmin(ctx context.Context) error {
	count, err := DB.Admin.Query().Where(admin.Username("admin")).Count(ctx)
	if err != nil {
		return fmt.Errorf("failed to check admin existence: %w", err)
	}
	if count > 0 {
		log.Println("Default admin account already exists, skipping seed")
		return nil
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	if _, err := DB.Admin.Create().
		SetUsername("admin").
		SetPassword(string(hashedPassword)).
		SetDisplayName("Default Admin").
		SetStatus(1).
		Save(ctx); err != nil {
		return fmt.Errorf("failed to create default admin: %w", err)
	}

	log.Println("Default admin account created successfully (username: admin, password: admin123)")
	return nil
}

// seedDefaultCategories 创建默认分类
func seedDefaultCategories(ctx context.Context) error {
	defaultCategories := []struct {
		Name     string
		OrderNum int
	}{
		{Name: "双人对决", OrderNum: 0},
		{Name: "动作对战", OrderNum: 1},
		{Name: "体育竞技", OrderNum: 2},
		{Name: "冒险探索", OrderNum: 3},
		{Name: "角色扮演", OrderNum: 4},
		{Name: "策略模拟", OrderNum: 5},
		{Name: "枪战射击", OrderNum: 6},
		{Name: "休闲娱乐", OrderNum: 7},
		{Name: "街机游戏", OrderNum: 8},
		{Name: "特色登陆", OrderNum: 9},
	}

	for _, cat := range defaultCategories {
		count, err := DB.Category.Query().Where(category.Name(cat.Name)).Count(ctx)
		if err != nil {
			return fmt.Errorf("failed to check category existence for %s: %w", cat.Name, err)
		}
		if count > 0 {
			log.Printf("Category '%s' already exists, skipping", cat.Name)
			continue
		}

		if _, err := DB.Category.Create().SetName(cat.Name).SetOrderNum(cat.OrderNum).Save(ctx); err != nil {
			return fmt.Errorf("failed to create category %s: %w", cat.Name, err)
		}

		log.Printf("Category '%s' created successfully", cat.Name)
	}

	return nil
}

// seedDefaultSystemConfig 创建默认系统配置
func seedDefaultSystemConfig(ctx context.Context) error {
	hostCount, err := DB.SystemConfig.Query().Where(systemconfig.Key("moonlight_host")).Count(ctx)
	if err != nil {
		return fmt.Errorf("failed to check moonlight_host existence: %w", err)
	}
	if hostCount == 0 {
		if _, err := DB.SystemConfig.Create().
			SetKey("moonlight_host").
			SetValue("127.0.0.1").
			SetDescription("Moonlight server IP or hostname").
			Save(ctx); err != nil {
			return fmt.Errorf("failed to create moonlight_host config: %w", err)
		}
		log.Println("System config 'moonlight_host' created successfully (default: 127.0.0.1)")
	} else {
		log.Println("System config 'moonlight_host' already exists, skipping seed")
	}

	portCount, err := DB.SystemConfig.Query().Where(systemconfig.Key("moonlight_port")).Count(ctx)
	if err != nil {
		return fmt.Errorf("failed to check moonlight_port existence: %w", err)
	}
	if portCount == 0 {
		if _, err := DB.SystemConfig.Create().
			SetKey("moonlight_port").
			SetValue("").
			SetDescription("Moonlight server port (empty = auto-detect)").
			Save(ctx); err != nil {
			return fmt.Errorf("failed to create moonlight_port config: %w", err)
		}
		log.Println("System config 'moonlight_port' created successfully (default: empty/auto-detect)")
	} else {
		log.Println("System config 'moonlight_port' already exists, skipping seed")
	}

	return nil
}

// seedDefaultPlanSet 创建默认计费方案集并迁移现有数据
func seedDefaultPlanSet(ctx context.Context) error {
	count, err := DB.PlanSet.Query().Where(planset.IsDefault(1)).Count(ctx)
	if err != nil {
		return fmt.Errorf("failed to check default plan set: %w", err)
	}
	if count > 0 {
		log.Println("Default plan set already exists, skipping seed")
		return nil
	}

	ps, err := DB.PlanSet.Create().
		SetName("Default").
		SetDescription("默认计费方案集").
		SetIsDefault(1).
		SetStatus(1).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("failed to create default plan set: %w", err)
	}

	// Migrate existing default billing plan into this plan set, if any.
	defaultPlan, err := DB.BillingPlan.Query().
		Where(billingplan.IsDefault(1), billingplan.Status(1)).
		First(ctx)
	if err == nil {
		if _, err := defaultPlan.Update().
			SetPlanSetID(ps.ID).
			SetType("rate").
			Save(ctx); err != nil {
			return fmt.Errorf("failed to migrate default billing plan: %w", err)
		}
		if _, err := ps.Update().
			SetStandardPlanID(defaultPlan.ID).
			SetGlobalRatePlanID(defaultPlan.ID).
			Save(ctx); err != nil {
			return fmt.Errorf("failed to update plan set with default plan: %w", err)
		}
		log.Printf("Migrated default plan '%s' into default plan set", defaultPlan.Name)
	}

	log.Println("Default plan set created successfully")
	return nil
}

// Close 关闭数据库连接
func Close() error {
	return DB.Close()
}
