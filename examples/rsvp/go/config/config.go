// Package config reads the environment (and a local .env) once into a typed Config.
package config

import (
	"bufio"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env              string // APP_ENV
	Debug            bool   // APP_DEBUG
	URL              string // APP_URL, for links in mail
	Host             string // where to listen
	Port             string
	ShutdownTimeout  time.Duration
	LaravelCloud     bool
	DatabaseURL      string
	ConnectTimeout   int // seconds
	StatementTimeout int // seconds
	MaxConnections   int
	MailDSN          string
	MailFrom         string
	BcryptRounds     int
}

// Load reads .env (if present; real environment variables win) and then the environment.
func Load() Config {
	LoadDotEnv(".env")
	return FromEnv(os.Getenv)
}

// FromEnv builds the config from a lookup function, so tests can pass their own values.
func FromEnv(get func(string) string) Config {
	env := or(get("APP_ENV"), "production")
	c := Config{
		Env:              env,
		Debug:            truthy(get("APP_DEBUG")),
		URL:              strings.TrimRight(or(get("APP_URL"), "http://localhost:8000"), "/"),
		ShutdownTimeout:  time.Duration(intOr(get("SERVER_SHUTDOWN_TIMEOUT"), 20)) * time.Second,
		LaravelCloud:     truthy(get("LARAVEL_CLOUD")),
		DatabaseURL:      get("DATABASE_URL"),
		ConnectTimeout:   intOr(get("DB_CONNECT_TIMEOUT"), 5),
		StatementTimeout: intOr(get("DB_STATEMENT_TIMEOUT"), 10),
		MaxConnections:   intOr(get("DB_MAX_CONNECTIONS"), 10),
		MailDSN:          get("MAIL_DSN"),
		MailFrom:         or(get("MAIL_FROM"), "RSVP <rsvp@example.com>"),
		BcryptRounds:     intOr(get("BCRYPT_ROUNDS"), 12),
	}
	if c.DatabaseURL == "" && env != "production" {
		c.DatabaseURL = "postgres://postgres:secret@127.0.0.1:5432/app"
	}
	c.Host, c.Port = "127.0.0.1", "8000"
	if p := get("PORT"); p != "" || c.LaravelCloud {
		c.Host = "::"
		if validPort(p) {
			c.Port = p
		}
	}
	if h := get("SERVER_HOST"); h != "" {
		c.Host = h
	}
	if p := get("SERVER_PORT"); validPort(p) {
		c.Port = p
	}
	return c
}

// Addr is the host:port to listen on.
func (c Config) Addr() string { return net.JoinHostPort(c.Host, c.Port) }

// Local reports whether cookies may go without Secure (plain http in development).
func (c Config) Local() bool { return c.Env == "local" }

func (c Config) Production() bool { return c.Env == "production" }

// truthy reads booleans as Laravel Go and Rust read LARAVEL_CLOUD: 1, true, on, yes, any case.
func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

func validPort(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n > 0 && n < 65536 && strconv.Itoa(n) == p
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func intOr(v string, def int) int {
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return n
	}
	return def
}

// LoadDotEnv sets KEY=value lines from path into the environment, never overriding a variable
// that is already set. '#' starts a comment line; values may be wrapped in single or double quotes.
func LoadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(strings.TrimPrefix(key, "export ")), strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
			val = val[1 : len(val)-1]
		}
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, val)
		}
	}
}
