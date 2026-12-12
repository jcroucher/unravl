// Package commands is the console: the same binary serves (no arguments, or "serve") or runs a
// command by name, as `./app migrate --force`.
package commands

import (
	"context"
	"fmt"
	"io"
	"slices"

	"app/bootstrap"
	"app/config"
	"app/support"
)

type command struct {
	name, about string
	run         func(a *bootstrap.App, args []string, out, errOut io.Writer) int
}

var list = []command{
	{"list", "List the commands", nil},
	{"serve", "Serve the application (the default)", serve},
	{"migrate", "Run the database migrations", migrate("migrate")},
	{"migrate:fresh", "Drop all tables and re-run all migrations", migrate("migrate:fresh")},
	{"migrate:rollback", "Roll back the last batch of migrations", migrate("migrate:rollback")},
}

// Run runs the command named by args[0] (serve when there is none) and returns the exit code.
func Run(args []string, out, errOut io.Writer) int {
	name := "serve"
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	if name == "list" {
		fmt.Fprintln(out, "Usage: ./app <command> [options]\n\nAvailable commands:")
		for _, c := range list {
			fmt.Fprintf(out, "  %-18s %s\n", c.name, c.about)
		}
		return 0
	}
	i := slices.IndexFunc(list, func(c command) bool { return c.name == name })
	if i < 0 {
		fmt.Fprintf(errOut, "Command \"%s\" is not defined. Run ./app list.\n", name)
		return 1
	}
	cfg := config.Load()
	if cfg.Production() && cfg.DatabaseURL == "" {
		fmt.Fprintln(errOut, "DATABASE_URL is required in production.")
		return 1
	}
	a, err := bootstrap.New(cfg, errOut)
	if err != nil {
		fmt.Fprintln(errOut, support.Redact(err.Error()))
		return 1
	}
	defer a.DB.Close()
	return list[i].run(a, args, out, errOut)
}

// migrate runs one of the migrate commands. In production it refuses without --force.
func migrate(name string) func(a *bootstrap.App, args []string, out, errOut io.Writer) int {
	return func(a *bootstrap.App, args []string, out, errOut io.Writer) int {
		return Migrate(a, name, slices.Contains(args, "--force"), out, errOut)
	}
}

// Migrate is the migrate commands' logic, callable from tests.
func Migrate(a *bootstrap.App, name string, force bool, out, errOut io.Writer) int {
	if a.Config.Production() && !force {
		fmt.Fprintln(errOut, "Application in production. Use --force to run.")
		return 1
	}
	m, err := a.Migrator(out)
	if err == nil {
		ctx := context.Background()
		switch name {
		case "migrate":
			err = m.Migrate(ctx)
		case "migrate:fresh":
			err = m.Fresh(ctx)
		case "migrate:rollback":
			err = m.Rollback(ctx)
		}
	}
	if err != nil {
		fmt.Fprintln(errOut, "Migration failed: "+support.Redact(err.Error()))
		return 1
	}
	return 0
}
