package feature

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"app/commands"
	"app/tests"
)

func TestMigrateRollbackMigrate(t *testing.T) {
	a := tests.New(t)
	var out, errOut bytes.Buffer
	if code := commands.Migrate(a.App, "migrate", false, &out, &errOut); code != 0 || !strings.Contains(out.String(), "Nothing to migrate.") {
		t.Fatalf("second migrate: %d %s %s", code, out.String(), errOut.String())
	}
	out.Reset()
	if code := commands.Migrate(a.App, "migrate:rollback", false, &out, &errOut); code != 0 {
		t.Fatalf("rollback: %d %s", code, errOut.String())
	}
	tests.Contains(t, out.String(), "Rolled back: 2026_12_12_000005_create_rsvps_table", "Rolled back: 2026_12_12_000001_create_users_table")
	db, _ := a.DB.Get()
	var n int
	db.QueryRowContext(context.Background(), "SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename <> 'migrations'").Scan(&n)
	if n != 0 {
		t.Errorf("%d tables left after rollback", n)
	}
	out.Reset()
	if code := commands.Migrate(a.App, "migrate", false, &out, &errOut); code != 0 {
		t.Fatalf("migrate again: %d %s", code, errOut.String())
	}
	tests.Contains(t, out.String(), "Migrated: 2026_12_12_000001_create_users_table", "Migrated: 2026_12_12_000005_create_rsvps_table")
	db.QueryRowContext(context.Background(), "SELECT count(DISTINCT batch) FROM migrations").Scan(&n)
	if n != 1 {
		t.Errorf("%d batches", n)
	}
}

func TestMigrateRefusesInProductionWithoutForce(t *testing.T) {
	a := tests.New(t, map[string]string{"APP_ENV": "production", "NO_RESET": ""})
	for _, cmd := range []string{"migrate", "migrate:fresh", "migrate:rollback"} {
		var out, errOut bytes.Buffer
		if code := commands.Migrate(a.App, cmd, false, &out, &errOut); code != 1 {
			t.Errorf("%s ran in production without --force", cmd)
		}
		tests.Contains(t, errOut.String(), "--force")
	}
	var out, errOut bytes.Buffer
	if code := commands.Migrate(a.App, "migrate", true, &out, &errOut); code != 0 {
		t.Errorf("migrate --force: %d %s", code, errOut.String())
	}
}

func TestListCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := commands.Run([]string{"list"}, &out, &errOut); code != 0 {
		t.Fatalf("list exit %d", code)
	}
	tests.Contains(t, out.String(), "migrate", "migrate:fresh", "migrate:rollback", "serve")
	if code := commands.Run([]string{"nope"}, &out, &errOut); code != 1 {
		t.Errorf("unknown command exit %d", code)
	}
}
