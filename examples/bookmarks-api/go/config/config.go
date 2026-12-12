// Package config reads the environment once into a typed Config.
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
	Env              string
	Debug            bool
	Cloud            bool // LARAVEL_CLOUD is 1, true, on or yes (any case)
	Addr             string
	ShutdownTimeout  time.Duration
	DatabaseURL      string
	ConnectTimeout   time.Duration
	StatementTimeout time.Duration
	MaxConnections   int32
}

const localDatabaseURL = "postgres://postgres:secret@127.0.0.1:5432/app"

// Load builds the config from getenv (os.Getenv in the app, a map in tests).
func Load(getenv func(string) string) Config {
	c := Config{
		Env:              or(getenv("APP_ENV"), "production"),
		Debug:            truthy(getenv("APP_DEBUG")),
		Cloud:            truthy(getenv("LARAVEL_CLOUD")),
		ShutdownTimeout:  seconds(getenv("SERVER_SHUTDOWN_TIMEOUT"), 20),
		DatabaseURL:      getenv("DATABASE_URL"),
		ConnectTimeout:   seconds(getenv("DB_CONNECT_TIMEOUT"), 5),
		StatementTimeout: seconds(getenv("DB_STATEMENT_TIMEOUT"), 10),
		MaxConnections:   int32(positive(getenv("DB_MAX_CONNECTIONS"), 10)),
	}
	if c.DatabaseURL == "" && c.Env != "production" {
		c.DatabaseURL = localDatabaseURL
	}

	host, port := "127.0.0.1", "8000"
	if p := getenv("PORT"); p != "" || c.Cloud {
		host = "::"
		if validPort(p) {
			port = p
		}
	}
	if h := getenv("SERVER_HOST"); h != "" {
		host = h
	}
	if p := getenv("SERVER_PORT"); validPort(p) {
		port = p
	}
	c.Addr = net.JoinHostPort(host, port)
	return c
}

func (c Config) Production() bool { return c.Env == "production" }

// LoadDotEnv sets variables from a .env file that aren't already in the environment.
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
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
			val = val[1 : len(val)-1]
		}
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, val)
		}
	}
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

func or(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func positive(v string, d int) int {
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return n
	}
	return d
}

func seconds(v string, d int) time.Duration {
	return time.Duration(positive(v, d)) * time.Second
}

func validPort(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n > 0 && n < 65536
}
