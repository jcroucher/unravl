package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"
)

const usage = `Usage: bookmarks <command> [args]

Commands:
  serve                       Run the HTTP server (PORT env, default 8000)
  migrate                     Create missing tables
  migrate:fresh --force       Drop all tables and recreate the schema
  user:create <email> <name>  Create a user
  token:create <email>        Issue an API token for a user
`

// RunCommand runs an admin command against db. It returns an error whose
// message is meant for the operator; the caller exits non-zero on error.
func RunCommand(ctx context.Context, db *sql.DB, args []string, out io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return errors.New("no command given")
	}
	store := NewStore(db)
	cmd, rest := args[0], args[1:]

	switch cmd {
	case "migrate":
		if err := Migrate(ctx, db); err != nil {
			return err
		}
		fmt.Fprintln(out, "Migrated.")
		return nil

	case "migrate:fresh":
		if !hasFlag(rest, "--force") {
			return errors.New("migrate:fresh deletes all data; re-run with --force to confirm")
		}
		if err := Fresh(ctx, db); err != nil {
			return err
		}
		fmt.Fprintln(out, "Dropped all tables and re-ran migrations.")
		return nil

	case "user:create":
		pos := positional(rest)
		if len(pos) < 2 {
			return errors.New("usage: user:create <email> <name>")
		}
		email := strings.TrimSpace(pos[0])
		name := strings.TrimSpace(strings.Join(pos[1:], " "))
		if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
			return fmt.Errorf("invalid email address: %q", email)
		}
		if name == "" {
			return errors.New("name must not be empty")
		}
		if err := Migrate(ctx, db); err != nil {
			return err
		}
		u, err := store.CreateUser(ctx, email, name)
		if errors.Is(err, ErrEmailTaken) {
			return fmt.Errorf("a user with email %s already exists", strings.ToLower(email))
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "User created: #%d %s <%s>\n", u.ID, u.Name, u.Email)
		return nil

	case "token:create":
		pos := positional(rest)
		if len(pos) != 1 {
			return errors.New("usage: token:create <email>")
		}
		if err := Migrate(ctx, db); err != nil {
			return err
		}
		u, err := store.UserByEmail(ctx, pos[0])
		if errors.Is(err, ErrNotFound) {
			return fmt.Errorf("no user with email %s", pos[0])
		}
		if err != nil {
			return err
		}
		token, err := store.CreateToken(ctx, u.ID)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Token created for %s. It will not be shown again.\n", u.Email)
		fmt.Fprintf(out, "Token: %s\n", token)
		return nil

	case "help", "--help", "-h":
		fmt.Fprint(out, usage)
		return nil
	}
	fmt.Fprint(out, usage)
	return fmt.Errorf("unknown command %q", cmd)
}

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func positional(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "--") {
			out = append(out, a)
		}
	}
	return out
}
