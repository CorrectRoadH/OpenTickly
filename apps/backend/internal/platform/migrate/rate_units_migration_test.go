package migrate

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestMigration00026NormalizesBillableRateUnits(t *testing.T) {
	ctx := context.Background()
	baseDSN := testMigrationDatabaseURL(t)
	adminPool, err := pgxpool.New(ctx, baseDSN)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	defer adminPool.Close()

	schemaName := fmt.Sprintf("migrate_test_00026_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(ctx, fmt.Sprintf(`CREATE SCHEMA "%s"`, schemaName)); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminPool.Exec(context.Background(), fmt.Sprintf(`DROP SCHEMA IF EXISTS "%s" CASCADE`, schemaName))
	})

	config, err := pgxpool.ParseConfig(baseDSN)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schemaName
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("open scoped pool: %v", err)
	}
	defer pool.Close()

	db := stdlib.OpenDBFromPool(pool)
	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.UpToContext(ctx, db, "migrations", 25); err != nil {
		t.Fatalf("goose up to 25: %v", err)
	}

	// Seed v0.9.0 state (issue #214): workspace & workspace_user stored in cents by
	// BillableRatesPage, while project, project_user, and task stored in currency units.
	if _, err := pool.Exec(ctx, `
		insert into identity_users (id, email, full_name, password_hash, api_token, state, product_emails_disable_code, weekly_report_disable_code)
		values (1, 'owner@example.com', 'Owner', 'hash', 'test-api-token-00026', 'active', 'pcode', 'wcode');

		insert into tenant_organizations (id, name)
		values (1, 'Org');

		insert into tenant_workspaces (id, organization_id, name, default_currency, default_hourly_rate)
		values (1, 1, 'Main', 'EUR', 10600);

		insert into membership_workspace_members (id, workspace_id, user_id, email, full_name, role, state, hourly_rate, labor_cost)
		values (10, 1, 1, 'owner@example.com', 'Owner', 'admin', 'joined', 8500, 4500);

		insert into catalog_projects (id, workspace_id, name, active, billable, rate)
		values (20, 1, 'Client Work', true, true, 92);

		insert into catalog_project_users (project_id, user_id, role)
		values (20, 1, 'admin');

		insert into catalog_tasks (id, workspace_id, project_id, name)
		values (30, 1, 20, 'Task');

		insert into catalog_rates (workspace_id, type, level, level_id, amount, start_at, rate_change_mode, project_id, project_user_id, planned_task_id, workspace_user_id)
		values
			(1, 'billable_rates', 'workspace', 1, 10600, now(), 'override-all', null, null, null, null),
			(1, 'billable_rates', 'workspace_user', 10, 8500, now(), 'override-all', null, null, null, 10),
			(1, 'labor_costs', 'workspace_user', 10, 4500, now(), 'override-all', null, null, null, 10),
			(1, 'billable_rates', 'project', 20, 92, now(), 'override-all', 20, null, null, null),
			(1, 'billable_rates', 'project_user', 20000001, 100, now(), 'override-all', null, 20000001, null, null),
			(1, 'billable_rates', 'task', 30, 150, now(), 'override-all', null, null, 30, null);
	`); err != nil {
		t.Fatalf("seed v0.9.0 data: %v", err)
	}

	if err := Run(ctx, pool); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}

	var defaultHourlyRate, memberRate, memberCost, projectRate float64
	if err := pool.QueryRow(ctx, `select default_hourly_rate from tenant_workspaces where id = 1`).Scan(&defaultHourlyRate); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `select hourly_rate, labor_cost from membership_workspace_members where id = 10`).Scan(&memberRate, &memberCost); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `select rate from catalog_projects where id = 20`).Scan(&projectRate); err != nil {
		t.Fatal(err)
	}
	if defaultHourlyRate != 106 {
		t.Fatalf("tenant_workspaces.default_hourly_rate = %v, want 106", defaultHourlyRate)
	}
	if memberRate != 85 || memberCost != 45 {
		t.Fatalf("membership_workspace_members = (%v, %v), want (85, 45)", memberRate, memberCost)
	}
	if projectRate != 92 {
		t.Fatalf("catalog_projects.rate = %v, want 92", projectRate)
	}

	rows, err := pool.Query(ctx, `select level, type, amount from catalog_rates order by id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	want := map[string]float64{
		"workspace:billable_rates":      106,
		"workspace_user:billable_rates": 85,
		"workspace_user:labor_costs":    45,
		"project:billable_rates":        92,
		"project_user:billable_rates":   100,
		"task:billable_rates":           150,
	}
	got := map[string]float64{}
	for rows.Next() {
		var level, rateType string
		var amount float64
		if err := rows.Scan(&level, &rateType, &amount); err != nil {
			t.Fatal(err)
		}
		got[level+":"+rateType] = amount
	}
	for k, wantVal := range want {
		if got[k] != wantVal {
			t.Errorf("catalog_rates[%s] = %v, want %v", k, got[k], wantVal)
		}
	}
}

func testMigrationDatabaseURL(t *testing.T) string {
	t.Helper()
	if v := strings.TrimSpace(os.Getenv("DATABASE_URL")); v != "" {
		return v
	}
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test file path")
	}
	dir := filepath.Dir(currentFile)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("locate repository root")
		}
		dir = parent
	}
	f, err := os.Open(filepath.Join(dir, ".env.local"))
	if err != nil {
		t.Fatal("missing DATABASE_URL in environment or .env.local")
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		line = strings.TrimPrefix(line, "export ")
		if k, v, found := strings.Cut(line, "="); found && strings.TrimSpace(k) == "DATABASE_URL" {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	t.Fatal("missing DATABASE_URL in environment or .env.local")
	return ""
}
