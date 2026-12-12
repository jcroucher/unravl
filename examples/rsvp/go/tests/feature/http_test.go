package feature

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"app/tests"
)

func TestUpIsOKWithoutSessionOrDatabase(t *testing.T) {
	a := tests.New(t, map[string]string{"DATABASE_URL": "postgres://u:p@127.0.0.1:1/nowhere_test", "NO_RESET": ""})
	res := a.Client().Get("/up?x=%FF")
	tests.Status(t, res, 200)
	if res.Header().Get("Set-Cookie") != "" {
		t.Error("/up must not start a session")
	}
	if res.Header().Get("X-Content-Type-Options") != "nosniff" || res.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Error("security headers missing on /up")
	}
}

func TestUnknownPathIs404InTheRequestedFormat(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	res := c.Get("/nope")
	tests.Status(t, res, 404)
	tests.Contains(t, res.Body.String(), "<h1>404</h1>", "Not Found")
	res = c.Get("/nope", "Accept", "application/json")
	tests.Status(t, res, 404)
	if got := res.Body.String(); got != `{"message":"Not Found"}` {
		t.Errorf("json 404 body %s", got)
	}
	if res.Header().Get("X-Content-Type-Options") != "nosniff" || res.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Error("security headers missing")
	}
	// A tokenless POST to an unknown path is a 404, not a CSRF 403.
	tests.Status(t, c.PostRaw("/nope", "a=1"), 404)
}

func TestWrongVerbIs405WithAllow(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	cases := map[string]string{
		"/logout":      "POST",
		"/events":      "GET, HEAD, POST",
		"/login":       "GET, HEAD, POST",
		"/e/abc/rsvps": "POST",
	}
	for path, allow := range cases {
		res := c.Request(http.MethodDelete, path, nil)
		tests.Status(t, res, 405)
		if got := res.Header().Get("Allow"); got != allow {
			t.Errorf("%s Allow %q, want %q", path, got, allow)
		}
	}
	res := c.Get("/logout")
	tests.Status(t, res, 405)
	if res.Header().Get("Allow") != "POST" {
		t.Errorf("Allow %q", res.Header().Get("Allow"))
	}
	res = c.Request(http.MethodPut, "/events", nil, "Accept", "application/json")
	tests.Status(t, res, 405)
	tests.Contains(t, res.Body.String(), `{"message":"Method Not Allowed"}`)
}

func TestOptionsAndHead(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	res := c.Request(http.MethodOptions, "/events", nil)
	tests.Status(t, res, 200)
	if res.Header().Get("Allow") != "GET, HEAD, POST" || res.Body.Len() != 0 {
		t.Errorf("OPTIONS: Allow %q body %q", res.Header().Get("Allow"), res.Body.String())
	}
	tests.Status(t, c.Request(http.MethodOptions, "/nope", nil), 404)

	res = c.Request(http.MethodHead, "/login", nil)
	tests.Status(t, res, 200)
	if res.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Errorf("HEAD content type %q", res.Header().Get("Content-Type"))
	}
	// HEAD on an auth route behaves like GET: the redirect to /login.
	res = c.Request(http.MethodHead, "/events", nil)
	tests.Status(t, res, 302)
}

func TestPathsAreMatchedAsSent(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	tests.Status(t, c.Get("/login/"), 200)
	tests.Status(t, c.Get("/login///"), 200)
	tests.Status(t, c.Get("//login"), 404)
	tests.Status(t, c.Get("/LOGIN"), 404)
	tests.Status(t, c.Get("/events/../login"), 404)
}

func TestBadIdsAre404(t *testing.T) {
	a := tests.New(t)
	u := a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.ActingAs(u, "password123")
	for _, id := range []string{"abc", "+5", "-1", "5.0", "%205", "0x1", "99999999999999999999", "9223372036854775808"} {
		res := c.Get("/events/" + id)
		if res.Code != 404 {
			t.Errorf("/events/%s: %d, want 404", id, res.Code)
		}
	}
	tests.Status(t, c.Get("/events/007"), 404) // leading zeros parse (7), which doesn't exist
}

func TestBodyOver2MiBIs413(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	big := "name=" + strings.Repeat("a", 2<<20)
	res := c.PostRaw("/login", big)
	tests.Status(t, res, 413)
	res = c.PostRaw("/login", big, "Accept", "application/json")
	tests.Status(t, res, 413)
	tests.Contains(t, res.Body.String(), `{"message":"The POST data is too large."}`)
}

func TestMalformedInputIs400(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	tests.Status(t, c.Get("/login?x=%FF"), 400)
	tests.Status(t, c.Get("/login?x=%ZZ"), 400)
	tests.Status(t, c.Get("/login?x=a%00b"), 400)
	tok := c.Token()
	tests.Status(t, c.PostRaw("/login", "_token="+tok+"&email=%FF"), 400)
	tests.Status(t, c.PostRaw("/login", "_token="+tok+"&email=a%00"), 400)
	tests.Status(t, c.PostRaw("/login", "_token="+tok+"&email=%ZZ"), 400)
	// A malformed field doesn't hide the token: without it, the 403 comes first.
	tests.Status(t, c.PostRaw("/login", "email=%ZZ"), 403)

	for _, body := range []string{`{"email":`, `{"email":"\ud800"}`, "{\"email\":\"\xff\"}", `{"a":1} x`} {
		res := c.PostJSON("/login", body)
		if res.Code != 400 || res.Body.String() != `{"message":"The request body is not valid JSON."}` {
			t.Errorf("%q: %d %s", body, res.Code, res.Body.String())
		}
	}
	res := c.PostJSON("/login", `{"email":"a\u0000"}`)
	tests.Status(t, res, 400)
	tests.Contains(t, res.Body.String(), `{"message":"Bad Request"}`)
	// Valid JSON that isn't an object, or an empty body, is empty input: a 422.
	for _, body := range []string{`[1]`, `"x"`, ``, `   `} {
		res := c.PostJSON("/login", body)
		if res.Code != 422 {
			t.Errorf("%q: %d %s", body, res.Code, res.Body.String())
		}
	}
	// Unknown route with malformed input: route matching first.
	tests.Status(t, c.Get("/%FF"), 404)
}

func TestQueryAndFormParsingRules(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	tok := c.Token()
	// ';' is part of a value, the last repeat wins, values are trimmed.
	res := c.PostRaw("/register", "_token="+tok+"&name=x&name=+Ann+&email=a;b@example.com&password=password1&password_confirmation=password1", "Accept", "application/json")
	tests.Status(t, res, 422)
	tests.Contains(t, res.Body.String(), `"email":["The email field must be a valid email address."]`)
	// name[] makes a list, which isn't a string.
	res = c.PostRaw("/register", "_token="+tok+"&name[]=Ann&email=ann@example.com&password=password1&password_confirmation=password1", "Accept", "application/json")
	tests.Status(t, res, 422)
	tests.Contains(t, res.Body.String(), `{"message":"The name field must be a string.","errors":{"name":["The name field must be a string."]}}`)
}

func TestServerErrorHidesDetailsAndCredentials(t *testing.T) {
	a := tests.New(t, map[string]string{"DATABASE_URL": "postgres://ann:sup3rsecret@db.invalid:notaport/app_test", "NO_RESET": ""})
	c := a.Client()
	res := c.Get("/login")
	tests.Status(t, res, 500)
	tests.Contains(t, res.Body.String(), "Server Error")
	res = c.Get("/login", "Accept", "application/json")
	if res.Body.String() != `{"message":"Server Error"}` {
		t.Errorf("json 500 body %s", res.Body.String())
	}
	if strings.Contains(res.Body.String()+a.Logs.String(), "sup3rsecret") {
		t.Errorf("password leaked: %s", a.Logs.String())
	}
	if !strings.Contains(a.Logs.String(), "ERROR") {
		t.Error("the 500 was not logged")
	}
}

func TestUnreachableDatabaseAnswers500QuicklyNotHang(t *testing.T) {
	a := tests.New(t, map[string]string{"DATABASE_URL": "postgres://u:hunter22@10.255.255.1:5432/x_test?connect_timeout=1", "NO_RESET": ""})
	res := a.Client().Get("/login")
	tests.Status(t, res, 500)
	if strings.Contains(a.Logs.String(), "hunter22") {
		t.Error("password leaked")
	}
}

func TestJsonClientsGetJsonErrors(t *testing.T) {
	a := tests.New(t)
	c := a.Client()
	res := c.Get("/events", "Accept", "application/json")
	tests.Status(t, res, 401)
	if res.Body.String() != `{"message":"Unauthenticated."}` {
		t.Errorf("401 body %s", res.Body.String())
	}
	// HTML preferred when listed first.
	res = c.Get("/nope", "Accept", "text/html,application/json")
	tests.Contains(t, res.Body.String(), "<h1>404</h1>")
	// XHR accepting anything gets JSON.
	res = c.Get("/nope", "X-Requested-With", "XMLHttpRequest")
	tests.Contains(t, res.Body.String(), `{"message":"Not Found"}`)
	_ = url.Values{}
}
