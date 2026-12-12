package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"app/middleware"
	"app/tests"
)

func registerForm(name, email, pw string) url.Values {
	return url.Values{"name": {name}, "email": {email}, "password": {pw}, "password_confirmation": {pw}}
}

func TestRegisterStoresAHashAndLogsIn(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	res := c.Get("/register")
	tests.Status(t, res, 200)
	tests.Contains(t, res.Body.String(), `name="_token" value="`+c.Token()+`"`)

	res = c.Post("/register", registerForm("Ann", "  Ann@Example.COM ", "password123"))
	tests.Status(t, res, 302)
	if res.Header().Get("Location") != "/events" {
		t.Fatalf("Location %q", res.Header().Get("Location"))
	}
	db, _ := a.DB.Get()
	var email, hash string
	db.QueryRow("SELECT email, password FROM users").Scan(&email, &hash)
	if email != "ann@example.com" {
		t.Errorf("email stored as %q", email)
	}
	if hash == "password123" || !strings.HasPrefix(hash, "$2") {
		t.Errorf("password not hashed: %q", hash)
	}
	res = c.Get("/events")
	tests.Status(t, res, 200)
	tests.Contains(t, res.Body.String(), "My events", "Ann")
}

func TestRegisterValidation(t *testing.T) {
	a := tests.New(t)
	a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.Client()

	res := c.Post("/register", url.Values{"name": {"<b>Bob</b>"}, "email": {"not-an-email"}, "password": {"short"}, "password_confirmation": {"other"}})
	tests.Status(t, res, 302)
	if res.Header().Get("Location") != "/register" {
		t.Fatalf("Location %q", res.Header().Get("Location"))
	}
	page := c.Follow(res).Body.String()
	tests.Contains(t, page,
		"The email field must be a valid email address.",
		"The password field confirmation does not match.",
		`value="&lt;b&gt;Bob&lt;/b&gt;"`)
	if strings.Contains(page, "short") {
		t.Error("the password was refilled")
	}
	// Flash data lasts one request.
	if strings.Contains(c.Get("/register").Body.String(), "must be a valid email") {
		t.Error("errors survived a second request")
	}

	// The same email in another case is taken; JSON clients get 422 with Laravel's format.
	res = c.Request(http.MethodPost, "/register", strings.NewReader(`{"name":"Ann","email":"ANN@example.com","password":"password123","password_confirmation":"password123"}`),
		"Content-Type", "application/json", "Accept", "application/json", "X-CSRF-TOKEN", c.Token())
	tests.Status(t, res, 422)
	if got := res.Body.String(); got != `{"message":"The email has already been taken.","errors":{"email":["The email has already been taken."]}}` {
		t.Errorf("422 body %s", got)
	}
	res = c.Request(http.MethodPost, "/register", strings.NewReader(`{}`),
		"Content-Type", "application/json", "Accept", "application/json", "X-CSRF-TOKEN", c.Token())
	tests.Status(t, res, 422)
	if got := res.Body.String(); got != `{"message":"The name field is required. (and 2 more errors)","errors":{"name":["The name field is required."],"email":["The email field is required."],"password":["The password field is required."]}}` {
		t.Errorf("422 body %s", got)
	}
	// bcrypt's 72-byte limit is a validation error, not a 500.
	long := strings.Repeat("é", 40)
	res = c.Post("/register", registerForm("Cy", "cy@example.com", long), "Accept", "application/json")
	tests.Status(t, res, 422)
	tests.Contains(t, res.Body.String(), "The password field must not be greater than 72 bytes.")
}

func TestLogin(t *testing.T) {
	a := tests.New(t)
	u := a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.Client()

	res := c.Post("/login", url.Values{"email": {"ann@example.com"}, "password": {"wrong-password"}})
	tests.Status(t, res, 302)
	tests.Contains(t, c.Follow(res).Body.String(), "These credentials do not match our records.", `value="ann@example.com"`)
	res = c.Post("/login", url.Values{"email": {"nobody@example.com"}, "password": {"wrong-password"}})
	tests.Contains(t, c.Follow(res).Body.String(), "These credentials do not match our records.")

	before := c.Cookies[middleware.SessionCookie]
	oldToken := c.Token()
	res = c.Post("/login", url.Values{"email": {" ANN@example.com"}, "password": {"password123"}})
	tests.Status(t, res, 302)
	if res.Header().Get("Location") != "/events" {
		t.Fatalf("Location %q", res.Header().Get("Location"))
	}
	if after := c.Cookies[middleware.SessionCookie]; after == before || after == "" {
		t.Error("session id not regenerated on login")
	}
	if c.Token() == oldToken {
		t.Error("CSRF token not regenerated on login")
	}
	ck := res.Result().Cookies()[0]
	if !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || !ck.Secure || ck.Path != "/" {
		t.Errorf("cookie flags: %+v", ck)
	}
	tests.Contains(t, c.Get("/events").Body.String(), u.Name)
	// Guests only: a logged-in user is sent home from /login and /register.
	res = c.Get("/login")
	tests.Status(t, res, 302)
	if res.Header().Get("Location") != "/events" {
		t.Errorf("Location %q", res.Header().Get("Location"))
	}
}

func TestSixthFailedLoginInAMinuteIsRefused(t *testing.T) {
	a := tests.New(t)
	a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.Client()
	for i := 0; i < 5; i++ {
		c.Post("/login", url.Values{"email": {"ann@example.com"}, "password": {"nope-nope"}})
	}
	res := c.Post("/login", url.Values{"email": {"ann@example.com"}, "password": {"password123"}}, "Accept", "application/json")
	tests.Status(t, res, 422)
	tests.Contains(t, res.Body.String(), "Too many login attempts. Please try again in ")
	// Another IP isn't affected.
	other := a.Client()
	other.IP = "198.51.100.7"
	tests.Status(t, other.Post("/login", url.Values{"email": {"ann@example.com"}, "password": {"password123"}}), 302)
}

func TestProtectedPagesRedirectToLoginAndBack(t *testing.T) {
	a := tests.New(t)
	a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.Client()
	res := c.Get("/events/create")
	tests.Status(t, res, 302)
	if res.Header().Get("Location") != "/login" {
		t.Fatalf("Location %q", res.Header().Get("Location"))
	}
	res = c.Post("/login", url.Values{"email": {"ann@example.com"}, "password": {"password123"}})
	if res.Header().Get("Location") != "/events/create" {
		t.Errorf("intended redirect went to %q", res.Header().Get("Location"))
	}
	tests.Status(t, a.Client().Post("/events", url.Values{"title": {"x"}}), 302)
}

func TestLogout(t *testing.T) {
	a := tests.New(t)
	u := a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.ActingAs(u, "password123")
	tests.Status(t, c.Get("/logout"), 405)
	before := c.Cookies[middleware.SessionCookie]
	res := c.Post("/logout", url.Values{})
	tests.Status(t, res, 302)
	if res.Header().Get("Location") != "/" {
		t.Errorf("Location %q", res.Header().Get("Location"))
	}
	if c.Cookies[middleware.SessionCookie] == before {
		t.Error("session id kept after logout")
	}
	tests.Status(t, c.Get("/events"), 302)
}

func TestCSRF(t *testing.T) {
	a := tests.New(t)
	u := a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.ActingAs(u, "password123")
	form := url.Values{"title": {"Party"}, "date": {"2027-01-01"}, "location": {"Home"}}

	res := c.PostRaw("/events", form.Encode())
	tests.Status(t, res, 403)
	if res.Header().Get("X-CSRF-Error") != "token-mismatch" {
		t.Error("missing X-CSRF-Error")
	}
	tests.Contains(t, res.Body.String(), "Page Expired")
	bad := url.Values{"_token": {strings.Repeat("0", 64)}}
	for k, v := range form {
		bad[k] = v
	}
	tests.Status(t, c.Post("/events", bad), 403)
	res = c.PostRaw("/events", form.Encode(), "Accept", "application/json")
	tests.Status(t, res, 403)
	if res.Body.String() != `{"message":"CSRF token mismatch."}` {
		t.Errorf("json 403 %s", res.Body.String())
	}
	// Logout needs the token too.
	tests.Status(t, c.PostRaw("/logout", ""), 403)
	// The header works for JS-style clients; the session's token passes.
	res = c.PostRaw("/events", form.Encode(), "X-CSRF-TOKEN", c.Token())
	tests.Status(t, res, 302)
	tests.Status(t, c.Post("/events", form), 302)
	// Every form carries the token.
	for _, p := range []string{"/events/create", "/events"} {
		tests.Contains(t, c.Get(p).Body.String(), `name="_token" value="`+c.Token()+`"`)
	}
}
