// migrate_to_postgres is a one-off ETL tool: it reads every row out of the
// old MySQL database and re-inserts it into the new Postgres database via
// the ent client, in FK-dependency-safe table order. It is never imported
// by the running app -- run it once, by hand, during the cutover.
//
// Source (MySQL) connection is configured via MYSQL_SRC_* env vars (kept
// separate from DB_* so this tool can run side-by-side with the already
// Postgres-pointed app config). Destination (Postgres) reuses the normal
// config.Load() / DB_* env vars.
//
// Usage:
//
//	MYSQL_SRC_HOST=10.2.1.227 MYSQL_SRC_PORT=3306 MYSQL_SRC_USER=root \
//	MYSQL_SRC_PASSWORD=*** MYSQL_SRC_NAME=appdeck \
//	go run ./cmd/migrate_to_postgres
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"

	"appdeck/config"
	"appdeck/database"
	"appdeck/ent"

	_ "github.com/go-sql-driver/mysql"
)

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("missing required env var %s", key)
	}
	return v
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	ctx := context.Background()

	mysqlDSN := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&loc=Local",
		mustEnv("MYSQL_SRC_USER"),
		mustEnv("MYSQL_SRC_PASSWORD"),
		mustEnv("MYSQL_SRC_HOST"),
		getEnv("MYSQL_SRC_PORT", "3306"),
		mustEnv("MYSQL_SRC_NAME"),
	)
	mdb, err := sql.Open("mysql", mysqlDSN)
	if err != nil {
		log.Fatalf("failed to open MySQL source: %v", err)
	}
	defer mdb.Close()
	if err := mdb.PingContext(ctx); err != nil {
		log.Fatalf("failed to reach MySQL source: %v", err)
	}
	log.Println("Connected to MySQL source")

	cfg := config.Load()
	if err := database.InitPostgres(&cfg.Database); err != nil {
		log.Fatalf("failed to connect to Postgres destination: %v", err)
	}
	defer database.Close()
	log.Println("Connected to Postgres destination")

	log.Println("Creating Postgres schema (ent AutoMigrate)...")
	if err := database.AutoMigrate(); err != nil {
		log.Fatalf("failed to create Postgres schema: %v", err)
	}

	client := database.DB

	// Pass 1: entities with no (or only self-contained) FK dependencies.
	run(ctx, "users", migrateUsers, mdb, client)
	run(ctx, "categories", migrateCategories, mdb, client)
	run(ctx, "apps", migrateApps, mdb, client)
	run(ctx, "admins", migrateAdmins, mdb, client)
	run(ctx, "moonlight_hosts", migrateMoonlightHosts, mdb, client)
	run(ctx, "settings", migrateSettings, mdb, client)
	run(ctx, "system_config", migrateSystemConfig, mdb, client)
	run(ctx, "version", migrateVersion, mdb, client)
	run(ctx, "screensaver_videos", migrateScreensaverVideos, mdb, client)
	run(ctx, "save_storage_config", migrateSaveStorageConfig, mdb, client)
	run(ctx, "backup_schedules", migrateBackupSchedules, mdb, client)
	run(ctx, "global_recharge_packages", migrateGlobalRechargePackages, mdb, client)
	run(ctx, "user_save_data", migrateUserSaveData, mdb, client)

	// Pass 2: plan_sets and tenants reference billing_plans/plan_sets
	// (a circular pair), and billing_plans references plan_sets -- insert
	// plan_sets and tenants with those FK columns left NULL, then
	// billing_plans (which can now point at a real plan_set_id), then
	// backfill plan_sets/tenants.
	run(ctx, "plan_sets (pass 1, FKs deferred)", migratePlanSetsPass1, mdb, client)
	run(ctx, "tenants (pass 1, plan_set_id deferred)", migrateTenantsPass1, mdb, client)
	run(ctx, "billing_plans", migrateBillingPlans, mdb, client)
	run(ctx, "plan_sets (pass 2, backfill FKs)", migratePlanSetsPass2, mdb, client)
	run(ctx, "tenants (pass 2, backfill plan_set_id)", migrateTenantsPass2, mdb, client)

	// Pass 3: depends on users/tenants/apps/billing_plans/plan_sets.
	run(ctx, "registered_devices", migrateRegisteredDevices, mdb, client)
	run(ctx, "user_clients", migrateDeviceClients, mdb, client)
	run(ctx, "tenant_screensavers", migrateTenantScreensavers, mdb, client)
	run(ctx, "tenant_app_clicks", migrateTenantAppClicks, mdb, client)
	run(ctx, "admin_notebooks", migrateAdminNotebooks, mdb, client)
	run(ctx, "login_sessions", migrateLoginSessions, mdb, client)
	run(ctx, "shell_logs", migrateShellLogs, mdb, client)
	run(ctx, "recharge_orders", migrateRechargeOrders, mdb, client)
	run(ctx, "balance_logs", migrateBalanceLogs, mdb, client)
	run(ctx, "user_tenant_balances", migrateUserTenantBalances, mdb, client)

	// Pass 4: billing sessions and everything keyed off a session.
	run(ctx, "billing_sessions", migrateBillingSessions, mdb, client)
	run(ctx, "billing_session_segments", migrateBillingSessionSegments, mdb, client)
	run(ctx, "session_app_logs", migrateSessionAppLogs, mdb, client)

	// Pass 5: the apps<->categories many2many join.
	run(ctx, "app_categories", migrateAppCategories, mdb, client)

	log.Println("Migration complete.")
}

// run executes one table's migrate function and verifies the destination
// row count matches what was reported migrated, aborting loudly on mismatch
// rather than silently continuing to the next table.
func run(ctx context.Context, label string, fn func(context.Context, *sql.DB, *ent.Client) (migrated, total int, err error), mdb *sql.DB, client *ent.Client) {
	log.Printf("Migrating %s...", label)
	migrated, total, err := fn(ctx, mdb, client)
	if err != nil {
		log.Fatalf("  FAILED migrating %s: %v", label, err)
	}
	if migrated != total {
		log.Fatalf("  MISMATCH migrating %s: read %d source rows, migrated %d", label, total, migrated)
	}
	log.Printf("  OK: %d/%d rows", migrated, total)
}
