// Package commands is the console (artisan): the same binary serves or runs a command.
package commands

import (
	"context"
	"fmt"
	"io"
	"net/mail"
	"strings"
	"time"

	"app/bootstrap"
	"app/models"
	"app/support"
)

type command struct {
	usage string
	help  string
	run   func(a *bootstrap.App, args []string, force bool, out io.Writer) error
}

var commands map[string]command

func init() {
	commands = map[string]command{
		"serve":            {"serve", "Serve the application", serve},
		"list":             {"list", "List commands", list},
		"migrate":          {"migrate [--force]", "Run the database migrations", migrate("migrate")},
		"migrate:fresh":    {"migrate:fresh [--force]", "Drop all tables and re-run all migrations", migrate("migrate:fresh")},
		"migrate:rollback": {"migrate:rollback [--force]", "Roll back the last batch of migrations", migrate("migrate:rollback")},
		"user:create":      {"user:create <email> <name>", "Create a user", userCreate},
		"token:create":     {"token:create <email> [name]", "Create an API token for a user", tokenCreate},
	}
}

var order = []string{"list", "serve", "migrate", "migrate:fresh", "migrate:rollback", "token:create", "user:create"}

// usageError prints "Usage: ./app <usage>".
type usageError string

func (u usageError) Error() string { return "Usage: ./app " + string(u) }

// Run runs a command and returns its exit code. No arguments serves.
func Run(a *bootstrap.App, argv []string, stdout, stderr io.Writer) int {
	var args []string
	force := false
	for _, arg := range argv {
		if arg == "--force" {
			force = true
		} else {
			args = append(args, arg)
		}
	}
	name := "serve"
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	cmd, ok := commands[name]
	if !ok {
		fmt.Fprintf(stderr, "Command \"%s\" is not defined.\n", name)
		return 1
	}
	if err := cmd.run(a, args, force, stdout); err != nil {
		fmt.Fprintln(stderr, support.Redact(err.Error()))
		return 1
	}
	return 0
}

func serve(a *bootstrap.App, _ []string, _ bool, _ io.Writer) error {
	if a.Config.Production() && a.Config.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required in production.")
	}
	defer a.DB.Close()
	return support.Serve(a.Config.Addr, a, a.Config.ShutdownTimeout, a.Log)
}

func list(_ *bootstrap.App, _ []string, _ bool, out io.Writer) error {
	fmt.Fprintln(out, "Usage: ./app <command> [arguments]\n\nAvailable commands:")
	for _, n := range order {
		fmt.Fprintf(out, "  %-28s %s\n", commands[n].usage, commands[n].help)
	}
	return nil
}

func migrate(name string) func(*bootstrap.App, []string, bool, io.Writer) error {
	return func(a *bootstrap.App, _ []string, force bool, out io.Writer) error {
		if a.Config.Production() && !force {
			return fmt.Errorf("Application in production. Use --force to run.")
		}
		defer a.DB.Close()
		a.Migrator.Out = out
		ctx := context.Background()
		switch name {
		case "migrate:fresh":
			return a.Migrator.Fresh(ctx)
		case "migrate:rollback":
			return a.Migrator.Rollback(ctx)
		}
		return a.Migrator.Migrate(ctx)
	}
}

func userCreate(a *bootstrap.App, args []string, _ bool, out io.Writer) error {
	if len(args) < 2 {
		return usageError(commands["user:create"].usage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer a.DB.Close()
	user, err := CreateUser(ctx, a, args[0], args[1])
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "User created.\nID: %d\nEmail: %s\nName: %s\n", user.ID, user.Email, user.Name)
	return nil
}

// CreateUser validates and creates a user (email required|email|max:255|unique, name
// required|max:255).
func CreateUser(ctx context.Context, a *bootstrap.App, email, name string) (models.User, error) {
	v := &support.ValidationError{}
	e := v.String("email", blankToNil(models.NormaliseEmail(email)), true, isEmail, "The %s field must be a valid email address.", 255)
	v.String("name", blankToNil(strings.TrimSpace(name)), true, nil, "", 255)
	if e != nil && !v.Failed() {
		existing, err := models.FindUserByEmail(ctx, a.DB, *e)
		if err != nil {
			return models.User{}, err
		}
		if existing != nil {
			v.Add("email", "The email has already been taken.")
		}
	}
	if v.Failed() {
		return models.User{}, fmt.Errorf("%s", strings.Join(v.All(), "\n"))
	}
	return models.CreateUser(ctx, a.DB, *e, strings.TrimSpace(name))
}

func tokenCreate(a *bootstrap.App, args []string, _ bool, out io.Writer) error {
	if len(args) < 1 {
		return usageError(commands["token:create"].usage)
	}
	name := "cli"
	if len(args) > 1 && strings.TrimSpace(args[1]) != "" {
		name = strings.TrimSpace(args[1])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer a.DB.Close()
	user, err := models.FindUserByEmail(ctx, a.DB, args[0])
	if err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("No user with email %s.", models.NormaliseEmail(args[0]))
	}
	token, err := models.CreateToken(ctx, a.DB, user.ID, name)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Token created for %s.\nToken: %s\nCopy it now: it won't be shown again.\n", user.Email, token)
	return nil
}

func blankToNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func isEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s && addr.Name == ""
}
