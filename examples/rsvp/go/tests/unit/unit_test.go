package unit

import (
	"io"
	"log"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"app/config"
	appmail "app/mail"
	"app/models"
	"app/support"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestListeningRules(t *testing.T) {
	cases := []struct {
		env  map[string]string
		addr string
	}{
		{map[string]string{}, "127.0.0.1:8000"},
		{map[string]string{"PORT": "3000"}, "[::]:3000"},
		{map[string]string{"PORT": "nope"}, "[::]:8000"},
		{map[string]string{"PORT": "70000"}, "[::]:8000"},
		{map[string]string{"LARAVEL_CLOUD": "1"}, "[::]:8000"},
		{map[string]string{"LARAVEL_CLOUD": "TRUE", "PORT": "3000"}, "[::]:3000"},
		{map[string]string{"LARAVEL_CLOUD": "On"}, "[::]:8000"},
		{map[string]string{"LARAVEL_CLOUD": "yes"}, "[::]:8000"},
		{map[string]string{"LARAVEL_CLOUD": "0"}, "127.0.0.1:8000"},
		{map[string]string{"LARAVEL_CLOUD": "false"}, "127.0.0.1:8000"},
		{map[string]string{"PORT": "3000", "SERVER_HOST": "0.0.0.0", "SERVER_PORT": "9000"}, "0.0.0.0:9000"},
		{map[string]string{"LARAVEL_CLOUD": "1", "SERVER_PORT": "9001"}, "[::]:9001"},
	}
	for _, c := range cases {
		if got := config.FromEnv(env(c.env)).Addr(); got != c.addr {
			t.Errorf("%v: %s, want %s", c.env, got, c.addr)
		}
	}
}

func TestConfigDefaults(t *testing.T) {
	c := config.FromEnv(env(map[string]string{}))
	if c.Env != "production" || c.Debug || c.DatabaseURL != "" || c.ShutdownTimeout != 20*time.Second {
		t.Errorf("unsafe defaults: %+v", c)
	}
	if !config.FromEnv(env(map[string]string{"LARAVEL_CLOUD": "yes"})).LaravelCloud {
		t.Error("LARAVEL_CLOUD=yes not read as true")
	}
}

func TestDotEnvNeverOverridesTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".env")
	os.WriteFile(p, []byte("# comment\nUNRAVL_TEST_A=\"from file\"\nUNRAVL_TEST_B=file\n"), 0o600)
	t.Setenv("UNRAVL_TEST_B", "real")
	config.LoadDotEnv(p)
	defer os.Unsetenv("UNRAVL_TEST_A")
	if os.Getenv("UNRAVL_TEST_A") != "from file" || os.Getenv("UNRAVL_TEST_B") != "real" {
		t.Errorf("A=%q B=%q", os.Getenv("UNRAVL_TEST_A"), os.Getenv("UNRAVL_TEST_B"))
	}
}

func TestDatabaseURLHandling(t *testing.T) {
	if got := support.PlusMeansSpace("postgres://cloud:pre+flight@db:5432/main?x=a+b"); got != "postgres://cloud:pre%20flight@db:5432/main?x=a+b" {
		t.Errorf("plus: %s", got)
	}
	if got := support.Redact(`failed: postgres://ann:s3cret@host/db and password=s3cret`); strings.Contains(got, "s3cret") {
		t.Errorf("redact: %s", got)
	}
	_, err := support.Open(config.Config{DatabaseURL: "postgres://ann:s3cret@host:notaport/db"})
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("malformed URL error: %v", err)
	}
	if _, err := support.Open(config.Config{}); err == nil {
		t.Error("an empty DATABASE_URL must fail")
	}
}

func TestEmailsAreNormalised(t *testing.T) {
	if models.NormaliseEmail("  Ann@Example.COM ") != "ann@example.com" {
		t.Error("not normalised")
	}
}

func TestMailHeadersAreEncodedAndFilesWritten(t *testing.T) {
	dir := t.TempDir()
	wd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(wd)
	m, err := appmail.New("file", "RSVP <rsvp@example.com>", false, log.New(io.Discard, "", 0), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	msg := appmail.Message{Type: "rsvp-received", To: mail.Address{Name: "Ann\r\nBcc: evil@example.com", Address: "ann@example.com"},
		Subject: "Été\r\nBcc: evil@example.com", Text: "Hello"}
	if err := m.Send(msg); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "storage", "mail", "*.eml"))
	if len(files) != 1 {
		t.Fatalf("%d files", len(files))
	}
	b, _ := os.ReadFile(files[0])
	s := string(b)
	if strings.Contains(s, "\nBcc:") || !strings.Contains(s, "Subject: =?utf-8?q?") || !strings.Contains(s, "To: \"Ann Bcc: evil@example.com\" <ann@example.com>") {
		t.Errorf("headers:\n%s", s)
	}
}

func TestMailInProductionNeverWritesFiles(t *testing.T) {
	var buf strings.Builder
	m, _ := appmail.New("file", "rsvp@example.com", true, log.New(&buf, "", 0), time.Now)
	dir := t.TempDir()
	wd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(wd)
	m.Send(appmail.Message{Type: "rsvp-received", To: mail.Address{Name: "Ann", Address: "ann@example.com"}, Subject: "S", Text: "secret body"})
	if _, err := os.Stat(filepath.Join(dir, "storage")); err == nil {
		t.Error("wrote files in production")
	}
	if !strings.Contains(buf.String(), "a***@example.com") || strings.Contains(buf.String(), "secret body") || strings.Contains(buf.String(), "ann@") {
		t.Errorf("log summary %q", buf.String())
	}
}

func TestValidationMessageCountsEveryOtherMessage(t *testing.T) {
	e := support.NewErrors()
	e.Add("a", "first")
	if e.Message() != "first" {
		t.Error(e.Message())
	}
	e.Add("a", "second")
	if e.Message() != "first (and 1 more error)" {
		t.Error(e.Message())
	}
	e.Add("b", "third")
	if e.Message() != "first (and 2 more errors)" {
		t.Error(e.Message())
	}
}
