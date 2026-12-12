package support

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Database connects lazily, on first query, from DATABASE_URL.
type Database struct {
	URL              string
	Cloud            bool
	ConnectTimeout   time.Duration
	StatementTimeout time.Duration
	MaxConnections   int32

	mu   sync.Mutex
	pool *pgxpool.Pool
}

// PoolConfig parses the URL (a '+' in the credentials is a space on Laravel Cloud) and
// applies the timeouts unless the URL sets its own.
func (d *Database) PoolConfig() (*pgxpool.Config, error) {
	if d.URL == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	raw := d.URL
	if d.Cloud {
		raw = plusAsSpace(raw)
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_URL: %s", Redact(err.Error()))
	}
	if !strings.Contains(raw, "connect_timeout=") {
		cfg.ConnConfig.ConnectTimeout = d.ConnectTimeout
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["statement_timeout"]; !ok && !strings.Contains(raw, "statement_timeout") {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(d.StatementTimeout.Milliseconds(), 10)
	}
	if d.MaxConnections > 0 {
		cfg.MaxConns = d.MaxConnections
	}
	return cfg, nil
}

func (d *Database) Pool() (*pgxpool.Pool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pool != nil {
		return d.pool, nil
	}
	cfg, err := d.PoolConfig()
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, fmt.Errorf("database: %s", Redact(err.Error()))
	}
	d.pool = pool
	return pool, nil
}

func (d *Database) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pool != nil {
		d.pool.Close()
		d.pool = nil
	}
}

func (d *Database) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p, err := d.Pool()
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return p.Exec(ctx, sql, args...)
}

func (d *Database) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	p, err := d.Pool()
	if err != nil {
		return nil, err
	}
	return p.Query(ctx, sql, args...)
}

func (d *Database) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	p, err := d.Pool()
	if err != nil {
		return errRow{err}
	}
	return p.QueryRow(ctx, sql, args...)
}

type errRow struct{ err error }

func (e errRow) Scan(...any) error { return e.err }

// plusAsSpace turns '+' into %20 in a URL's user and password.
func plusAsSpace(raw string) string {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return raw
	}
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	at := strings.LastIndex(rest[:end], "@")
	if at < 0 {
		return raw
	}
	return scheme + "://" + strings.ReplaceAll(rest[:at], "+", "%20") + rest[at:]
}

var credentials = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)\S*@`)

// Redact removes user:password@ from anything shaped like a URL, before it is logged.
func Redact(s string) string { return credentials.ReplaceAllString(s, "${1}[redacted]@") }
