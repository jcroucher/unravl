package support

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"app/config"
)

// DB opens the database lazily, on first use, so /up and commands that don't need it never
// connect. A bad DATABASE_URL is an error on every use (a 500), never a crash at startup.
type DB struct {
	cfg  config.Config
	once sync.Once
	db   *sql.DB
	err  error
}

func NewDB(cfg config.Config) *DB { return &DB{cfg: cfg} }

// Get returns the pool, opening it on first call.
func (d *DB) Get() (*sql.DB, error) {
	d.once.Do(func() { d.db, d.err = Open(d.cfg) })
	return d.db, d.err
}

func (d *DB) Close() {
	if d.db != nil {
		d.db.Close()
	}
}

// Open parses DATABASE_URL with pgx's parser and returns a small pool. It doesn't connect.
func Open(cfg config.Config) (*sql.DB, error) {
	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	raw := cfg.DatabaseURL
	if cfg.LaravelCloud {
		raw = PlusMeansSpace(raw)
	}
	pc, err := pgx.ParseConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_URL: %s", Redact(err.Error()))
	}
	q := queryOf(raw)
	if q.Get("connect_timeout") == "" {
		pc.ConnectTimeout = time.Duration(cfg.ConnectTimeout) * time.Second
	}
	if q.Get("statement_timeout") == "" {
		pc.RuntimeParams["statement_timeout"] = strconv.Itoa(cfg.StatementTimeout * 1000)
	}
	db := stdlib.OpenDB(*pc)
	db.SetMaxOpenConns(cfg.MaxConnections)
	db.SetMaxIdleConns(cfg.MaxConnections)
	db.SetConnMaxIdleTime(5 * time.Minute)
	return db, nil
}

// DatabaseName is the database a URL points at (tests refuse to reset one not ending in _test).
func DatabaseName(raw string) string {
	pc, err := pgx.ParseConfig(raw)
	if err != nil {
		return ""
	}
	return pc.Database
}

func queryOf(raw string) url.Values {
	if _, q, ok := strings.Cut(raw, "?"); ok {
		v, _ := url.ParseQuery(q)
		return v
	}
	return url.Values{}
}

// PlusMeansSpace turns '+' in a URL's user and password into %20, as Laravel Go and Rust do on
// Laravel Cloud.
func PlusMeansSpace(raw string) string {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return raw
	}
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
	}
	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return raw
	}
	return scheme + "://" + strings.ReplaceAll(rest[:at], "+", "%20") + rest[at:]
}

var (
	credentials = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.\-]*://)[^\s@]*@`)
	passwordKV  = regexp.MustCompile(`(?i)(password=)\S+`)
)

// Redact removes user:password@ from anything shaped like a URL (and password=...), before it is
// logged or printed.
func Redact(s string) string {
	return passwordKV.ReplaceAllString(credentials.ReplaceAllString(s, "${1}[redacted]@"), "${1}[redacted]")
}
