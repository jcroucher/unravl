// Package tests builds the app as bootstrap does, against the test database, and sends it
// requests in-process with a cookie jar.
package tests

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"app/bootstrap"
	"app/config"
	"app/middleware"
	"app/models"
	"app/support"
)

type TestApp struct {
	*bootstrap.App
	Logs *bytes.Buffer
	t    *testing.T
}

// Env is the test configuration: APP_ENV=testing, debug off, the array mailer, fast bcrypt and
// the test DATABASE_URL from ./run test. overrides win.
func Env(overrides map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := overrides[k]; ok {
			return v
		}
		switch k {
		case "APP_ENV":
			return "testing"
		case "APP_DEBUG":
			return "false"
		case "APP_URL":
			return "http://rsvp.test"
		case "MAIL_DSN":
			return "array"
		case "BCRYPT_ROUNDS":
			return "4"
		case "DATABASE_URL":
			return os.Getenv("DATABASE_URL")
		}
		return ""
	}
}

// New builds the app with a fresh, migrated test database.
func New(t *testing.T, overrides ...map[string]string) *TestApp {
	t.Helper()
	o := map[string]string{}
	if len(overrides) > 0 {
		o = overrides[0]
	}
	cfg := config.FromEnv(Env(o))
	logs := &bytes.Buffer{}
	a, err := bootstrap.New(cfg, logs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.DB.Close)
	ta := &TestApp{App: a, Logs: logs, t: t}
	if _, reset := o["NO_RESET"]; !reset {
		ta.Fresh()
	}
	return ta
}

// Fresh drops every table and migrates, refusing any database not named *_test.
func (a *TestApp) Fresh() {
	a.t.Helper()
	if name := support.DatabaseName(a.Config.DatabaseURL); !strings.HasSuffix(name, "_test") {
		a.t.Fatalf("refusing to reset database %q: its name must end in _test (run ./run test)", name)
	}
	m, err := a.Migrator(io.Discard)
	if err != nil {
		a.t.Fatal(err)
	}
	if err := m.Fresh(context.Background()); err != nil {
		a.t.Fatal(err)
	}
}

// CreateUser stores a user with a hashed password.
func (a *TestApp) CreateUser(name, email, password string) *models.User {
	a.t.Helper()
	db, err := a.DB.Get()
	if err != nil {
		a.t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	u, err := models.CreateUser(context.Background(), db, name, email, string(hash), time.Now().UTC())
	if err != nil {
		a.t.Fatal(err)
	}
	return u
}

// Client keeps cookies across requests, like a browser.
type Client struct {
	app     *TestApp
	Cookies map[string]string
	IP      string
}

func (a *TestApp) Client() *Client {
	return &Client{app: a, Cookies: map[string]string{}, IP: "192.0.2.1"}
}

// ActingAs logs the client in as u, through the login form.
func (a *TestApp) ActingAs(u *models.User, password string) *Client {
	a.t.Helper()
	c := a.Client()
	res := c.Post("/login", url.Values{"email": {u.Email}, "password": {password}})
	if res.Code != http.StatusFound || res.Header().Get("Location") != "/events" {
		a.t.Fatalf("login as %s failed: %d %s", u.Email, res.Code, res.Header().Get("Location"))
	}
	return c
}

// Do sends a request in-process and keeps the cookies it sets.
func (c *Client) Do(req *http.Request) *httptest.ResponseRecorder {
	req.RemoteAddr = c.IP + ":40000"
	for k, v := range c.Cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	rec := httptest.NewRecorder()
	c.app.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.MaxAge < 0 {
			delete(c.Cookies, ck.Name)
		} else {
			c.Cookies[ck.Name] = ck.Value
		}
	}
	return rec
}

// Request builds a request; headers are name, value pairs.
func (c *Client) Request(method, path string, body io.Reader, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return c.Do(req)
}

func (c *Client) Get(path string, headers ...string) *httptest.ResponseRecorder {
	return c.Request(http.MethodGet, path, nil, headers...)
}

// Post sends a form with the current session's CSRF token (unless the form sets _token).
func (c *Client) Post(path string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	if _, set := form["_token"]; !set {
		form = cloneForm(form)
		form.Set("_token", c.Token())
	}
	return c.PostRaw(path, form.Encode(), headers...)
}

// PostRaw sends a form body exactly as given.
func (c *Client) PostRaw(path, body string, headers ...string) *httptest.ResponseRecorder {
	return c.Request(http.MethodPost, path, strings.NewReader(body),
		append([]string{"Content-Type", "application/x-www-form-urlencoded"}, headers...)...)
}

// PostJSON sends a JSON body with the CSRF token in X-CSRF-TOKEN and Accept: application/json.
func (c *Client) PostJSON(path, body string) *httptest.ResponseRecorder {
	return c.Request(http.MethodPost, path, strings.NewReader(body),
		"Content-Type", "application/json", "Accept", "application/json", "X-CSRF-TOKEN", c.Token())
}

// Token reads the CSRF token from the client's current session (login and logout replace it).
func (c *Client) Token() string {
	c.app.t.Helper()
	if tok := c.sessionToken(); tok != "" {
		return tok
	}
	c.Get("/") // any page starts a session and creates its token
	return c.sessionToken()
}

func (c *Client) sessionToken() string {
	id := c.Cookies[middleware.SessionCookie]
	if id == "" {
		return ""
	}
	db, err := c.app.DB.Get()
	if err != nil {
		c.app.t.Fatal(err)
	}
	var tok string
	db.QueryRow("SELECT COALESCE(payload->>'_token', '') FROM sessions WHERE id = $1", id).Scan(&tok)
	return tok
}

// Follow GETs the Location of a redirect.
func (c *Client) Follow(res *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	c.app.t.Helper()
	loc := res.Header().Get("Location")
	if loc == "" {
		c.app.t.Fatalf("not a redirect: %d", res.Code)
	}
	return c.Get(loc)
}

func cloneForm(f url.Values) url.Values {
	out := url.Values{}
	for k, v := range f {
		out[k] = append([]string(nil), v...)
	}
	return out
}

// Contains fails the test unless body contains every want.
func Contains(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("body does not contain %q:\n%s", w, body)
		}
	}
}

// Status fails the test unless res has the status.
func Status(t *testing.T, res *httptest.ResponseRecorder, want int) {
	t.Helper()
	if res.Code != want {
		t.Fatalf("status %d, want %d; body:\n%s", res.Code, want, res.Body.String())
	}
}
