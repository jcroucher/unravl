package feature

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/tests"
)

func TestUpIs200WithoutAuthOrDatabase(t *testing.T) {
	a := tests.New(t, tests.Env("DATABASE_URL", "postgres://u:p@127.0.0.1:1/nothing_test?connect_timeout=1"))
	for _, path := range []string{"/up", "/up/", "/up?x=%ZZ&y=%00"} {
		a.Request("GET", path, nil, "", "Accept", "text/html").ExpectBody(t, 200, `{"status":"up"}`)
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	a := tests.Setup(t)
	for _, path := range []string{"/up", "/api/bookmarks", "/nope"} {
		res := a.Request("GET", path, nil, "")
		if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("X-Frame-Options") != "SAMEORIGIN" {
			t.Fatalf("%s: headers %v", path, res.Header)
		}
	}
}

func TestUnknownRoutes(t *testing.T) {
	a := tests.Setup(t)
	notFound := `{"message":"Not Found"}`
	for _, path := range []string{"/api/nope", "//api/bookmarks", "/api//bookmarks", "/API/bookmarks", "/api/bookmarks/1/x", "/api/./bookmarks", "/api/x/../bookmarks", "/api"} {
		a.Request("GET", path, nil, "", "Accept", "application/json").ExpectBody(t, 404, notFound)
	}
	// Under /api/ always JSON; elsewhere by Accept.
	a.Request("GET", "/api/nope", nil, "", "Accept", "text/html").ExpectBody(t, 404, notFound)
	html := a.Request("GET", "/nope", nil, "", "Accept", "text/html").Expect(t, 404)
	if !strings.HasPrefix(html.Header.Get("Content-Type"), "text/html") || !strings.Contains(html.Body, "Not Found") {
		t.Fatalf("want an HTML 404, got %v %s", html.Header, html.Body)
	}
	if a.Request("GET", "/nope", nil, "").Header.Get("Content-Type") == "application/json" {
		t.Fatal("no Accept outside /api/ should get HTML")
	}
	for accept, json := range map[string]bool{
		"application/json":                      true,
		"application/vnd.api+json":              true,
		"text/html, application/json":           false,
		"text/html;q=0.5, application/json":     true,
		"text/html;q=x, application/json;q=0.1": true,
		"*/*":                                   false,
	} {
		got := a.Request("GET", "/nope", nil, "", "Accept", accept).Header.Get("Content-Type") == "application/json"
		if got != json {
			t.Errorf("Accept %q: json %v, want %v", accept, got, json)
		}
	}
	xhr := a.Request("GET", "/nope", nil, "", "X-Requested-With", "XMLHttpRequest")
	if xhr.Body != notFound+"\n" {
		t.Fatalf("XHR without Accept should get JSON, got %s", xhr.Body)
	}
}

func TestWrongVerbIs405WithAllowEvenWithoutAuth(t *testing.T) {
	a := tests.Setup(t)
	for path, allow := range map[string]string{
		"/api/bookmarks":     "GET, HEAD, POST",
		"/api/bookmarks/":    "GET, HEAD, POST",
		"/api/bookmarks/1":   "DELETE",
		"/api/bookmarks/abc": "DELETE",
		"/up":                "GET, HEAD",
	} {
		for _, method := range []string{"PUT", "PATCH", "FOO"} {
			res := a.Request(method, path, nil, "", "Accept", "application/json")
			res.ExpectBody(t, 405, `{"message":"Method Not Allowed"}`)
			if res.Header.Get("Allow") != allow {
				t.Fatalf("%s %s: Allow %q, want %q", method, path, res.Header.Get("Allow"), allow)
			}
		}
		opt := a.Request("OPTIONS", path, nil, "").Expect(t, 200)
		if opt.Body != "" || opt.Header.Get("Allow") != allow {
			t.Fatalf("OPTIONS %s: Allow %q body %q", path, opt.Header.Get("Allow"), opt.Body)
		}
	}
	a.Request("OPTIONS", "/nope", nil, "").Expect(t, 404)
}

func TestHeadAnswersLikeGetWithoutABody(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	srv := httptest.NewServer(a)
	defer srv.Close()
	for _, c := range []struct {
		path, token string
		status      int
	}{{"/api/bookmarks", tok, 200}, {"/api/bookmarks", "", 401}, {"/up", "", 200}} {
		req, _ := http.NewRequest("HEAD", srv.URL+c.path, nil)
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != c.status || len(body) != 0 || res.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("HEAD %s: %d %v %q", c.path, res.StatusCode, res.Header, body)
		}
	}
}

func TestBodyOver2MiBIs413BeforeAuth(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	big := `{"url":"https://a.test","title":"` + strings.Repeat("x", 2<<20) + `"}`
	tooLarge := `{"message":"The POST data is too large."}`
	a.Request("POST", "/api/bookmarks", big, "").ExpectBody(t, 413, tooLarge)
	a.Request("POST", "/api/bookmarks", big, tok).ExpectBody(t, 413, tooLarge)
	// Exactly 2 MiB is allowed through to validation.
	exact := `{"url":"https://a.test","title":"` + strings.Repeat("x", 2<<20-35) + `"}`
	if len(exact) != 2<<20 {
		t.Fatalf("len %d", len(exact))
	}
	a.Request("POST", "/api/bookmarks", exact, tok).Expect(t, 422)
	// Unknown routes are 404 whatever the body.
	a.Request("POST", "/api/nope", big, "").Expect(t, 404)
}

func TestInvalidJSONIs400AfterAuth(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	invalid := `{"message":"The request body is not valid JSON."}`
	for _, body := range []string{
		`{"url":`,
		`{"url": "https://a.test"} x`,
		"{\"url\": \"https://a.test/\xff\"}",
		"{\"url\": \"https://a.test/\x01\"}",
		`{"url": "https://a.test/\ud800"}`,
		`{"url": "https://a.test/\udc00"}`,
		`{"url": "https://a.test/\ud800A"}`,
	} {
		a.Request("POST", "/api/bookmarks", body, tok).ExpectBody(t, 400, invalid)
		a.Request("POST", "/api/bookmarks", body, "").ExpectBody(t, 401, unauthenticated)
	}
	// A valid surrogate pair is fine.
	res := a.Request("POST", "/api/bookmarks", `{"url": "https://a.test/", "title": "😀"}`, tok).Expect(t, 201)
	if !strings.Contains(res.Body, `"title":"😀"`) {
		t.Fatalf("body %s", res.Body)
	}
}

func TestMalformedInputIs400AfterAuth(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	bad := `{"message":"Bad Request"}`
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/bookmarks?tag=%ZZ", ""},
		{"GET", "/api/bookmarks?tag=%FF", ""},
		{"GET", "/api/bookmarks?tag=a%00b", ""},
		{"GET", "/api/bookmarks?%ZZ=1", ""},
		{"POST", "/api/bookmarks", `{"url": "https://a.test", "title": "a\u0000b"}`},
		{"POST", "/api/bookmarks", `{"url": "https://a.test", "tags": ["\u0000"]}`},
		{"DELETE", "/api/bookmarks/%FF", ""},
		{"DELETE", "/api/bookmarks/1%00", ""},
	} {
		var body any
		if c.body != "" {
			body = c.body
		}
		a.Request(c.method, c.path, body, tok).ExpectBody(t, 400, bad)
		a.Request(c.method, c.path, body, "").ExpectBody(t, 401, unauthenticated)
	}
}

func TestServerErrorHidesDetails(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	a.DB.Exec(context.Background(), "DROP TABLE bookmarks")
	a.Request("GET", "/api/bookmarks", nil, tok).ExpectBody(t, 500, `{"message":"Server Error"}`)
	if !strings.Contains(a.Log.String(), "bookmarks") {
		t.Fatalf("the error was not logged: %q", a.Log.String())
	}
	html := a.Request("GET", "/nope", nil, "", "Accept", "text/html")
	if strings.Contains(html.Body, "<script") {
		t.Fatal("unescaped HTML")
	}
}
