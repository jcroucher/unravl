package support

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
)

// migrationLock is the pg_advisory_lock key, so two instances deploying at once don't both migrate.
const migrationLock = 7305_2026

// Migrator runs the embedded database/migrations/*.sql files ("-- up" and "-- down" sections),
// tracked in a migrations table in batches, as Laravel's migrator does.
type Migrator struct {
	DB    *sql.DB
	Files fs.FS // the .sql files at its root
	Out   io.Writer
}

type migration struct{ name, up, down string }

func (m *Migrator) load() ([]migration, error) {
	names, err := fs.Glob(m.Files, "*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var list []migration
	for _, n := range names {
		b, err := fs.ReadFile(m.Files, n)
		if err != nil {
			return nil, err
		}
		up, down, ok := strings.Cut(string(b), "-- down")
		if !ok {
			return nil, fmt.Errorf("%s has no -- down section", n)
		}
		list = append(list, migration{strings.TrimSuffix(n, ".sql"), strings.TrimPrefix(strings.TrimSpace(up), "-- up"), down})
	}
	return list, nil
}

// locked runs fn on one dedicated connection holding the advisory lock. Waiting for the lock is
// exempt from the statement timeout; the connection's previous timeout is restored afterwards.
func (m *Migrator) locked(ctx context.Context, fn func(*sql.Conn) error) error {
	conn, err := m.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var prev string
	if err := conn.QueryRowContext(ctx, "SHOW statement_timeout").Scan(&prev); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "SET statement_timeout = 0"); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLock); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", migrationLock)
	if _, err := conn.ExecContext(ctx, "SELECT set_config('statement_timeout', $1, false)", prev); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS migrations (
		id SERIAL PRIMARY KEY, migration TEXT NOT NULL UNIQUE, batch INTEGER NOT NULL)`); err != nil {
		return err
	}
	return fn(conn)
}

// Migrate runs every migration not yet recorded, in name order, as one new batch.
func (m *Migrator) Migrate(ctx context.Context) error {
	list, err := m.load()
	if err != nil {
		return err
	}
	return m.locked(ctx, func(conn *sql.Conn) error {
		done := map[string]bool{}
		rows, err := conn.QueryContext(ctx, "SELECT migration FROM migrations")
		if err != nil {
			return err
		}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return err
			}
			done[n] = true
		}
		rows.Close()
		var batch int
		if err := conn.QueryRowContext(ctx, "SELECT COALESCE(MAX(batch), 0) + 1 FROM migrations").Scan(&batch); err != nil {
			return err
		}
		ran := 0
		for _, mg := range list {
			if done[mg.name] {
				continue
			}
			if err := inTx(ctx, conn, mg.up, "INSERT INTO migrations (migration, batch) VALUES ($1, $2)", mg.name, batch); err != nil {
				return fmt.Errorf("%s: %w", mg.name, err)
			}
			fmt.Fprintf(m.Out, "Migrated: %s\n", mg.name)
			ran++
		}
		if ran == 0 {
			fmt.Fprintln(m.Out, "Nothing to migrate.")
		}
		return nil
	})
}

// Rollback runs the down sections of the last batch, newest first.
func (m *Migrator) Rollback(ctx context.Context) error {
	list, err := m.load()
	if err != nil {
		return err
	}
	byName := map[string]migration{}
	for _, mg := range list {
		byName[mg.name] = mg
	}
	return m.locked(ctx, func(conn *sql.Conn) error {
		rows, err := conn.QueryContext(ctx, `SELECT migration FROM migrations
			WHERE batch = (SELECT MAX(batch) FROM migrations) ORDER BY migration DESC`)
		if err != nil {
			return err
		}
		var names []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return err
			}
			names = append(names, n)
		}
		rows.Close()
		if len(names) == 0 {
			fmt.Fprintln(m.Out, "Nothing to rollback.")
		}
		for _, n := range names {
			mg, ok := byName[n]
			if !ok {
				return fmt.Errorf("migration %s not found", n)
			}
			if err := inTx(ctx, conn, mg.down, "DELETE FROM migrations WHERE migration = $1", n); err != nil {
				return fmt.Errorf("%s: %w", n, err)
			}
			fmt.Fprintf(m.Out, "Rolled back: %s\n", n)
		}
		return nil
	})
}

// Fresh drops every table in the current schema (not the schema itself), then migrates.
func (m *Migrator) Fresh(ctx context.Context) error {
	rows, err := m.DB.QueryContext(ctx, "SELECT tablename FROM pg_tables WHERE schemaname = current_schema()")
	if err != nil {
		return err
	}
	var tables []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return err
		}
		tables = append(tables, t)
	}
	rows.Close()
	for _, t := range tables {
		// The name comes from pg_tables, never from input; quoted as an identifier.
		if _, err := m.DB.ExecContext(ctx, `DROP TABLE IF EXISTS "`+strings.ReplaceAll(t, `"`, `""`)+`" CASCADE`); err != nil {
			return err
		}
	}
	if len(tables) > 0 {
		fmt.Fprintln(m.Out, "Dropped all tables.")
	}
	return m.Migrate(ctx)
}

func inTx(ctx context.Context, conn *sql.Conn, script, record string, args ...any) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, script); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, record, args...); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
