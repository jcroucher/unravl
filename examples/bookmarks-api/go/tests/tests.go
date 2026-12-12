// Package tests builds the app as bootstrap does, against a fresh test database, and sends
// it requests in-process.
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"app/bootstrap"
	"app/config"
	"app/models"
)

type App struct {
	*bootstrap.App
	T   *testing.T
	Log *bytes.Buffer // everything the app logged
}

// Env is the test environment: APP_ENV=testing, APP_DEBUG=false and the test database,
// whatever the developer's .env says. Extra key/value pairs override it.
func Env(overrides ...string) func(string) string {
	env := map[string]string{"APP_ENV": "testing", "APP_DEBUG": "false", "DATABASE_URL": os.Getenv("DATABASE_URL")}
	for i := 0; i+1 < len(overrides); i += 2 {
		env[overrides[i]] = overrides[i+1]
	}
	return func(k string) string { return env[k] }
}

// New builds the app without touching the database.
func New(t *testing.T, env func(string) string) *App {
	t.Helper()
	buf := &bytes.Buffer{}
	a := &App{App: bootstrap.New(config.Load(env), log.New(buf, "", 0)), T: t, Log: buf}
	a.Migrator.Out = io.Discard
	t.Cleanup(a.DB.Close)
	return a
}

// Setup builds the app and resets the test database (refusing any database not named *_test).
func Setup(t *testing.T) *App {
	t.Helper()
	a := New(t, Env())
	cfg, err := pgxpool.ParseConfig(a.Config.DatabaseURL)
	if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatalf("refusing to reset a database whose name doesn't end in _test (DATABASE_URL)")
	}
	if err := a.Migrator.Fresh(context.Background()); err != nil {
		t.Fatalf("migrate:fresh: %v", err)
	}
	return a
}

func (a *App) CreateUser(email, name string) models.User {
	a.T.Helper()
	u, err := models.CreateUser(context.Background(), a.DB, email, name)
	if err != nil {
		a.T.Fatal(err)
	}
	return u
}

// ActingAs returns a bearer token for the user.
func (a *App) ActingAs(u models.User) string {
	a.T.Helper()
	tok, err := models.CreateToken(context.Background(), a.DB, u.ID, "test")
	if err != nil {
		a.T.Fatal(err)
	}
	return tok
}

type Response struct {
	Status int
	Header http.Header
	Body   string
}

// JSON decodes the body into a generic value.
func (r Response) JSON(t *testing.T) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(r.Body), &v); err != nil {
		t.Fatalf("body is not JSON: %q", r.Body)
	}
	return v
}

// Request sends a request in-process. body: nil, a string (sent as is) or a value (as JSON);
// either way with Content-Type application/json. headers: "Name", "value" pairs; a token is
// sent as Authorization: Bearer.
func (a *App) Request(method, target string, body any, token string, headers ...string) Response {
	a.T.Helper()
	var rd io.Reader
	if body != nil {
		s, ok := body.(string)
		if !ok {
			b, err := json.Marshal(body)
			if err != nil {
				a.T.Fatal(err)
			}
			s = string(b)
		}
		rd = strings.NewReader(s)
	}
	req := httptest.NewRequest(method, "http://localhost"+target, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	return Response{Status: rec.Code, Header: rec.Header(), Body: rec.Body.String()}
}

// Expect fails the test unless the status matches.
func (r Response) Expect(t *testing.T, status int) Response {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status %d, want %d; body %s", r.Status, status, r.Body)
	}
	return r
}

// ExpectBody fails unless status and body (ignoring the trailing newline) match exactly.
func (r Response) ExpectBody(t *testing.T, status int, body string) {
	t.Helper()
	r.Expect(t, status)
	if got := strings.TrimSuffix(r.Body, "\n"); got != body {
		t.Fatalf("body\n got %s\nwant %s", got, body)
	}
}
