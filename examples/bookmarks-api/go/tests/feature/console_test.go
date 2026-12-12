package feature

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"app/commands"
	"app/tests"
)

func artisan(a *tests.App, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := commands.Run(a.App, args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func tableExists(a *tests.App, name string) bool {
	var ok bool
	a.DB.QueryRow(context.Background(), "SELECT to_regclass($1) IS NOT NULL", name).Scan(&ok)
	return ok
}

func TestMigrateRollbackMigrate(t *testing.T) {
	a := tests.Setup(t)
	if code, out, _ := artisan(a, "migrate"); code != 0 || out != "Nothing to migrate.\n" {
		t.Fatalf("second migrate: %d %q", code, out)
	}
	code, out, errOut := artisan(a, "migrate:rollback")
	if code != 0 || !strings.Contains(out, "Rolled back: 2026_12_10_000003_create_bookmarks_table") || tableExists(a, "users") {
		t.Fatalf("rollback: %d %q %q", code, out, errOut)
	}
	if code, out, _ := artisan(a, "migrate:rollback"); code != 0 || out != "Nothing to rollback.\n" {
		t.Fatalf("empty rollback: %d %q", code, out)
	}
	code, out, _ = artisan(a, "migrate")
	if code != 0 || !strings.Contains(out, "Migrated: 2026_12_10_000001_create_users_table") || !tableExists(a, "bookmarks") {
		t.Fatalf("migrate: %d %q", code, out)
	}
	if code, _, _ := artisan(a, "migrate:fresh"); code != 0 || !tableExists(a, "bookmarks") {
		t.Fatal("migrate:fresh failed")
	}
}

func TestMigrationsRefuseInProductionWithoutForce(t *testing.T) {
	tests.Setup(t)
	a := tests.New(t, tests.Env("APP_ENV", "production"))
	for _, cmd := range []string{"migrate", "migrate:fresh", "migrate:rollback"} {
		code, _, errOut := artisan(a, cmd)
		if code != 1 || errOut != "Application in production. Use --force to run.\n" {
			t.Fatalf("%s: %d %q", cmd, code, errOut)
		}
	}
	if code, out, errOut := artisan(a, "migrate", "--force"); code != 0 || out != "Nothing to migrate.\n" {
		t.Fatalf("migrate --force: %d %q %q", code, out, errOut)
	}
}

func TestUserCreate(t *testing.T) {
	a := tests.Setup(t)
	code, out, _ := artisan(a, "user:create", "  Ann@Example.COM ", "Ann Smith")
	if code != 0 || !strings.Contains(out, "Email: ann@example.com") {
		t.Fatalf("%d %q", code, out)
	}
	for _, c := range []struct {
		args []string
		err  string
	}{
		{[]string{"user:create", "ann@example.com", "Ann"}, "The email has already been taken.\n"},
		{[]string{"user:create", "ANN@example.com ", "Ann"}, "The email has already been taken.\n"},
		{[]string{"user:create", "not-an-email", "X"}, "The email field must be a valid email address.\n"},
		{[]string{"user:create", "x@example.com", " "}, "The name field is required.\n"},
		{[]string{"user:create", "x@example.com"}, "Usage: ./app user:create <email> <name>\n"},
		{[]string{"user:create"}, "Usage: ./app user:create <email> <name>\n"},
		{[]string{"token:create"}, "Usage: ./app token:create <email> [name]\n"},
		{[]string{"token:create", "nobody@example.com"}, "No user with email nobody@example.com.\n"},
		{[]string{"nope"}, "Command \"nope\" is not defined.\n"},
	} {
		code, _, errOut := artisan(a, c.args...)
		if code != 1 || errOut != c.err {
			t.Fatalf("%v: %d %q", c.args, code, errOut)
		}
	}
}

func TestTokenCreateIssuesAWorkingToken(t *testing.T) {
	a := tests.Setup(t)
	artisan(a, "user:create", "ann@example.com", "Ann")
	code, out, _ := artisan(a, "token:create", "ANN@example.com")
	var token string
	for _, line := range strings.Split(out, "\n") {
		if t, ok := strings.CutPrefix(line, "Token: "); ok {
			token = t
		}
	}
	if code != 0 || token == "" || !strings.Contains(out, "won't be shown again") {
		t.Fatalf("%d %q", code, out)
	}
	a.Request("GET", "/api/bookmarks", nil, token).Expect(t, 200)
	var name string
	a.DB.QueryRow(context.Background(), "SELECT name FROM personal_access_tokens").Scan(&name)
	if name != "cli" {
		t.Fatalf("token name %q, want cli", name)
	}
}

func TestList(t *testing.T) {
	a := tests.New(t, tests.Env())
	code, out, _ := artisan(a, "list")
	if code != 0 || !strings.Contains(out, "user:create <email> <name>") {
		t.Fatalf("%d %q", code, out)
	}
}

func TestDatabasePasswordNeverAppearsInOutput(t *testing.T) {
	for _, url := range []string{
		"postgres://user:hunter2@127.0.0.1:notaport/x_test",
		"postgres://user:hunter2@127.0.0.1:1/x_test?connect_timeout=1",
		"postgres://user:hunter2@[::1/x_test",
	} {
		a := tests.New(t, tests.Env("DATABASE_URL", url))
		_, out, errOut := artisan(a, "migrate")
		_, out2, errOut2 := artisan(a, "token:create", "ann@example.com")
		res := a.Request("GET", "/api/bookmarks", nil, "1|"+strings.Repeat("a", 64))
		all := out + errOut + out2 + errOut2 + res.Body + a.Log.String()
		if res.Status != 500 || errOut == "" || strings.Contains(all, "hunter2") {
			t.Fatalf("%s: status %d, output %q", url, res.Status, all)
		}
	}
	// Debug on shows the message, still without the password.
	a := tests.New(t, tests.Env("DATABASE_URL", "postgres://user:hunter2@127.0.0.1:notaport/x_test", "APP_DEBUG", "true"))
	res := a.Request("GET", "/api/bookmarks", nil, "1|"+strings.Repeat("a", 64))
	if res.Status != 500 || strings.Contains(res.Body+a.Log.String(), "hunter2") {
		t.Fatalf("debug: %s", res.Body)
	}
}

func TestServeRefusesToStartInProductionWithoutADatabaseURL(t *testing.T) {
	a := tests.New(t, tests.Env("APP_ENV", "production", "DATABASE_URL", "", "SERVER_PORT", "1"))
	code, _, errOut := artisan(a)
	if code != 1 || errOut != "DATABASE_URL is required in production.\n" {
		t.Fatalf("%d %q", code, errOut)
	}
}
