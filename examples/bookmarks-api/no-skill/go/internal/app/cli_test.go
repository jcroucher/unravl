package app

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func newDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "cli.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func run(t *testing.T, db *sql.DB, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := RunCommand(context.Background(), db, args, &out)
	return out.String(), err
}

var tokenLine = regexp.MustCompile(`(?m)^Token: ([0-9a-f]{64})$`)

func TestUserAndTokenCreateIssueWorkingToken(t *testing.T) {
	db := newDB(t)
	if _, err := run(t, db, "migrate"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, db, "user:create", "Ann@Example.com", "Ann", "Smith"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, db, "token:create", "ann@example.com")
	if err != nil {
		t.Fatal(err)
	}
	m := tokenLine.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no Token: line in %q", out)
	}
	store := NewStore(db)
	uid, err := store.UserIDForToken(context.Background(), m[1])
	if err != nil {
		t.Fatalf("token does not authenticate: %v", err)
	}
	u, _ := store.UserByEmail(context.Background(), "ANN@example.com")
	if u.ID != uid || u.Name != "Ann Smith" || u.Email != "ann@example.com" {
		t.Errorf("user = %+v (token user %d)", u, uid)
	}

	// A second token is different and both work.
	out2, _ := run(t, db, "token:create", "ann@example.com")
	m2 := tokenLine.FindStringSubmatch(out2)
	if m2 == nil || m2[1] == m[1] {
		t.Fatalf("second token not distinct: %q", out2)
	}
	if _, err := store.UserIDForToken(context.Background(), m[1]); err != nil {
		t.Error("first token stopped working")
	}
}

func TestUserCreateErrors(t *testing.T) {
	db := newDB(t)
	if _, err := run(t, db, "user:create", "a@example.com", "A"); err != nil {
		t.Fatal(err)
	}
	cases := [][]string{
		{"user:create", "a@example.com", "Dup"},
		{"user:create", "A@EXAMPLE.COM", "Dup case"},
		{"user:create", "not-an-email", "X"},
		{"user:create", "b@example.com"},
		{"user:create"},
	}
	for _, args := range cases {
		if _, err := run(t, db, args...); err == nil {
			t.Errorf("%v: expected error", args)
		}
	}
}

func TestTokenCreateUnknownUser(t *testing.T) {
	db := newDB(t)
	_, err := run(t, db, "token:create", "ghost@example.com")
	if err == nil || !strings.Contains(err.Error(), "no user") {
		t.Errorf("err = %v", err)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	db := newDB(t)
	for i := 0; i < 3; i++ {
		if _, err := run(t, db, "migrate"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMigrateFresh(t *testing.T) {
	db := newDB(t)
	run(t, db, "user:create", "a@example.com", "A")

	if _, err := run(t, db, "migrate:fresh"); err == nil {
		t.Error("migrate:fresh without --force should refuse")
	}
	if _, err := NewStore(db).UserByEmail(context.Background(), "a@example.com"); err != nil {
		t.Error("data was dropped without --force")
	}

	if _, err := run(t, db, "migrate:fresh", "--force"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(db).UserByEmail(context.Background(), "a@example.com"); err != ErrNotFound {
		t.Errorf("user survived migrate:fresh: %v", err)
	}
	// Schema is usable again.
	if _, err := run(t, db, "user:create", "a@example.com", "A"); err != nil {
		t.Error(err)
	}
}

func TestUnknownCommand(t *testing.T) {
	db := newDB(t)
	if _, err := run(t, db, "frobnicate"); err == nil {
		t.Error("expected error")
	}
	if _, err := run(t, db); err == nil {
		t.Error("expected error with no command")
	}
}
