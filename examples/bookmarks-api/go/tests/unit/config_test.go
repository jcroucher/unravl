package unit

import (
	"testing"
	"time"

	"app/config"
	"app/support"
)

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestListeningRules(t *testing.T) {
	cases := []struct {
		env  []string
		addr string
	}{
		{nil, "127.0.0.1:8000"},
		{[]string{"PORT", "3000"}, "[::]:3000"},
		{[]string{"PORT", "abc"}, "[::]:8000"},
		{[]string{"PORT", "70000"}, "[::]:8000"},
		{[]string{"LARAVEL_CLOUD", "1"}, "[::]:8000"},
		{[]string{"LARAVEL_CLOUD", "1", "PORT", "3000"}, "[::]:3000"},
		{[]string{"LARAVEL_CLOUD", "0"}, "127.0.0.1:8000"},
		{[]string{"LARAVEL_CLOUD", "false"}, "127.0.0.1:8000"},
		{[]string{"SERVER_HOST", "0.0.0.0"}, "0.0.0.0:8000"},
		{[]string{"SERVER_HOST", "0.0.0.0", "SERVER_PORT", "9000", "PORT", "3000", "LARAVEL_CLOUD", "1"}, "0.0.0.0:9000"},
		{[]string{"SERVER_PORT", "9000", "PORT", "3000"}, "[::]:9000"},
	}
	for _, v := range []string{"1", "true", "TRUE", "on", "On", "yes", "YES"} {
		cases = append(cases, struct {
			env  []string
			addr string
		}{[]string{"LARAVEL_CLOUD", v, "PORT", "3000"}, "[::]:3000"})
		if !config.Load(env("LARAVEL_CLOUD", v)).Cloud {
			t.Errorf("LARAVEL_CLOUD=%s is not true", v)
		}
	}
	for _, c := range cases {
		if got := config.Load(env(c.env...)).Addr; got != c.addr {
			t.Errorf("%v: %s, want %s", c.env, got, c.addr)
		}
	}
}

func TestDefaults(t *testing.T) {
	c := config.Load(env())
	if c.Env != "production" || c.Debug || c.DatabaseURL != "" || c.ShutdownTimeout != 20*time.Second ||
		c.ConnectTimeout != 5*time.Second || c.StatementTimeout != 10*time.Second || c.MaxConnections != 10 {
		t.Fatalf("%+v", c)
	}
	if local := config.Load(env("APP_ENV", "local")); local.DatabaseURL == "" {
		t.Fatal("local needs a default DATABASE_URL")
	}
}

func TestDatabaseURL(t *testing.T) {
	db := support.Database{URL: "postgres://cloud:pre+flight@db:5432/main?sslmode=require", ConnectTimeout: 5 * time.Second, StatementTimeout: 10 * time.Second, MaxConnections: 10}
	cfg, err := db.PoolConfig()
	if err != nil || cfg.ConnConfig.Password != "pre+flight" {
		t.Fatalf("off Cloud a + is a plus: %v %v", cfg, err)
	}
	if cfg.ConnConfig.ConnectTimeout != 5*time.Second || cfg.ConnConfig.RuntimeParams["statement_timeout"] != "10000" || cfg.MaxConns != 10 {
		t.Fatal("timeouts or pool size not applied")
	}
	if cfg.ConnConfig.TLSConfig == nil {
		t.Fatal("sslmode=require was not honoured")
	}
	db.Cloud = true
	if cfg, _ := db.PoolConfig(); cfg.ConnConfig.Password != "pre flight" || cfg.ConnConfig.User != "cloud" {
		t.Fatalf("on Cloud a + is a space: %q", cfg.ConnConfig.Password)
	}
	db.URL = "postgres://u:p@db/main?connect_timeout=2&statement_timeout=500"
	if cfg, _ := db.PoolConfig(); cfg.ConnConfig.ConnectTimeout != 2*time.Second || cfg.ConnConfig.RuntimeParams["statement_timeout"] != "500" {
		t.Fatal("the URL's timeouts must win")
	}
}

func TestRedact(t *testing.T) {
	got := support.Redact("cannot parse postgres://user:s3cr@t@host:x/db: bad port")
	if got != "cannot parse postgres://[redacted]@host:x/db: bad port" {
		t.Fatal(got)
	}
}

func TestURLRule(t *testing.T) {
	for url, want := range map[string]bool{
		"https://example.com":            true,
		"HTTP://example.com/a?b=c#d":     true,
		"https://例え.jp":                  true,
		"https://example.com:99999":      true,
		"https://user:pass@example.com/": true,
		"http://127.0.0.1:8000/x":        true,
		"http://[::1]:80/":               true,
		"http://localhost":               true,
		"https://example.com/a b":        false,
		"https://":                       false,
		"http:///x":                      false,
		"ftp://example.com":              false,
		"example.com":                    false,
		"https://exa mple.com":           false,
		"https://example.com/\t":         false,
		"https://ex_ample.com":           false,
		"http://[nothex]/":               false,
		"https://example.com:":           false,
		"javascript:alert(1)":            false,
	} {
		if got := support.IsURL(url); got != want {
			t.Errorf("%q: %v, want %v", url, got, want)
		}
	}
}
