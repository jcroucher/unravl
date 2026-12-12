package support

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Migrator runs the embedded database/migrations/*.sql files ("-- up" / "-- down").
type Migrator struct {
	DB    *Database
	Files fs.FS
	Out   io.Writer
}

const migrationLock = 7_302_017_311 // pg_advisory_lock key for this app's migrations

type migration struct{ name, up, down string }

func (m *Migrator) load() ([]migration, error) {
	names, err := fs.Glob(m.Files, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []migration
	for _, n := range names {
		b, err := fs.ReadFile(m.Files, n)
		if err != nil {
			return nil, err
		}
		up, down, ok := strings.Cut(string(b), "-- down")
		if !ok {
			return nil, fmt.Errorf("migration %s has no -- down section", n)
		}
		out = append(out, migration{strings.TrimSuffix(n, ".sql"), strings.Replace(up, "-- up", "", 1), down})
	}
	return out, nil
}

// locked runs fn on one dedicated connection holding the migration advisory lock. Waiting for
// the lock is exempt from the statement timeout.
func (m *Migrator) locked(ctx context.Context, fn func(*pgxpool.Conn) error) error {
	pool, err := m.DB.Pool()
	if err != nil {
		return err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var timeout string
	if err := conn.QueryRow(ctx, "SELECT current_setting('statement_timeout')").Scan(&timeout); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, "SET statement_timeout = 0"); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", int64(migrationLock)); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", int64(migrationLock))
	if _, err := conn.Exec(ctx, "SELECT set_config('statement_timeout', $1, false)", timeout); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS migrations (
		id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)`); err != nil {
		return err
	}
	return fn(conn)
}

func (m *Migrator) Migrate(ctx context.Context) error {
	all, err := m.load()
	if err != nil {
		return err
	}
	return m.locked(ctx, func(c *pgxpool.Conn) error {
		ran := map[string]bool{}
		rows, _ := c.Query(ctx, "SELECT migration FROM migrations")
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, n := range names {
			ran[n] = true
		}
		var batch int
		if err := c.QueryRow(ctx, "SELECT COALESCE(MAX(batch), 0) + 1 FROM migrations").Scan(&batch); err != nil {
			return err
		}
		count := 0
		for _, mg := range all {
			if ran[mg.name] {
				continue
			}
			err := pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, mg.up); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, "INSERT INTO migrations (migration, batch) VALUES ($1, $2)", mg.name, batch)
				return err
			})
			if err != nil {
				return fmt.Errorf("%s: %w", mg.name, err)
			}
			fmt.Fprintf(m.Out, "Migrated: %s\n", mg.name)
			count++
		}
		if count == 0 {
			fmt.Fprintln(m.Out, "Nothing to migrate.")
		}
		return nil
	})
}

func (m *Migrator) Rollback(ctx context.Context) error {
	all, err := m.load()
	if err != nil {
		return err
	}
	byName := map[string]migration{}
	for _, mg := range all {
		byName[mg.name] = mg
	}
	return m.locked(ctx, func(c *pgxpool.Conn) error {
		rows, _ := c.Query(ctx, `SELECT migration FROM migrations
			WHERE batch = (SELECT MAX(batch) FROM migrations) ORDER BY migration DESC`)
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(names) == 0 {
			fmt.Fprintln(m.Out, "Nothing to rollback.")
			return nil
		}
		for _, n := range names {
			mg, ok := byName[n]
			if !ok {
				return fmt.Errorf("migration %s not found", n)
			}
			err := pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, mg.down); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, "DELETE FROM migrations WHERE migration = $1", n)
				return err
			})
			if err != nil {
				return fmt.Errorf("%s: %w", n, err)
			}
			fmt.Fprintf(m.Out, "Rolled back: %s\n", n)
		}
		return nil
	})
}

// Fresh drops every table in the current schema (not the schema itself), then migrates.
func (m *Migrator) Fresh(ctx context.Context) error {
	err := m.locked(ctx, func(c *pgxpool.Conn) error {
		rows, _ := c.Query(ctx, "SELECT tablename FROM pg_tables WHERE schemaname = current_schema()")
		tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, t := range tables {
			if _, err := c.Exec(ctx, "DROP TABLE IF EXISTS "+pgx.Identifier{t}.Sanitize()+" CASCADE"); err != nil {
				return err
			}
		}
		fmt.Fprintln(m.Out, "Dropped all tables.")
		return nil
	})
	if err != nil {
		return err
	}
	return m.Migrate(ctx)
}
