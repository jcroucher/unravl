package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type testEnv struct {
	t     *testing.T
	db    *sql.DB
	store *Store
	srv   *httptest.Server
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	store := NewStore(db)
	// Deterministic, strictly increasing clock.
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tick := 0
	store.Now = func() time.Time { tick++; return base.Add(time.Duration(tick) * time.Second) }
	srv := httptest.NewServer((&Server{Store: store}).Handler())
	t.Cleanup(func() { srv.Close(); db.Close() })
	return &testEnv{t: t, db: db, store: store, srv: srv}
}

// userToken creates a user and returns a fresh token for them.
func (e *testEnv) userToken(email string) string {
	e.t.Helper()
	ctx := context.Background()
	u, err := e.store.CreateUser(ctx, email, "Test User")
	if err != nil {
		e.t.Fatal(err)
	}
	tok, err := e.store.CreateToken(ctx, u.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return tok
}

type resp struct {
	status int
	header http.Header
	body   map[string]any
	raw    string
}

func (e *testEnv) do(method, path, token, body string) resp {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Accept", "application/json")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(res.Body)
	r := resp{status: res.StatusCode, header: res.Header, raw: buf.String()}
	if buf.Len() > 0 {
		if err := json.Unmarshal(buf.Bytes(), &r.body); err != nil {
			e.t.Fatalf("response is not a JSON object: %q", buf.String())
		}
	}
	return r
}

func (e *testEnv) create(token, body string) map[string]any {
	e.t.Helper()
	r := e.do("POST", "/api/bookmarks", token, body)
	if r.status != http.StatusCreated {
		e.t.Fatalf("create: status %d body %s", r.status, r.raw)
	}
	return r.body["data"].(map[string]any)
}

func (e *testEnv) list(token, query string) []any {
	e.t.Helper()
	r := e.do("GET", "/api/bookmarks"+query, token, "")
	if r.status != http.StatusOK {
		e.t.Fatalf("list: status %d body %s", r.status, r.raw)
	}
	return r.body["data"].([]any)
}

func urls(items []any) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.(map[string]any)["url"].(string))
	}
	return out
}

func TestRequiresAuthentication(t *testing.T) {
	e := newEnv(t)
	e.userToken("a@example.com")
	cases := []struct{ method, path, auth string }{
		{"GET", "/api/bookmarks", ""},
		{"POST", "/api/bookmarks", ""},
		{"DELETE", "/api/bookmarks/1", ""},
		{"GET", "/api/bookmarks", "Bearer not-a-real-token"},
		{"GET", "/api/bookmarks", "Basic Zm9vOmJhcg=="},
		{"GET", "/api/bookmarks", "Bearer "},
	}
	for _, c := range cases {
		req, _ := http.NewRequest(c.method, e.srv.URL+c.path, strings.NewReader(`{"url":"https://x.com"}`))
		req.Header.Set("Accept", "application/json")
		if c.auth != "" {
			req.Header.Set("Authorization", c.auth)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s (auth %q): got %d, want 401", c.method, c.path, c.auth, res.StatusCode)
		}
		if ct := res.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("401 content type = %q", ct)
		}
	}
}

func TestCreateBookmarkFullAndMinimal(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")

	b := e.create(tok, `{"url":"https://go.dev","title":"Go","tags":["go","lang"]}`)
	if b["url"] != "https://go.dev" || b["title"] != "Go" {
		t.Errorf("unexpected bookmark: %v", b)
	}
	if tags := b["tags"].([]any); len(tags) != 2 || tags[0] != "go" || tags[1] != "lang" {
		t.Errorf("tags = %v", tags)
	}
	if _, ok := b["id"].(float64); !ok {
		t.Errorf("id missing or not a number: %v", b["id"])
	}
	if _, err := time.Parse(time.RFC3339Nano, b["created_at"].(string)); err != nil {
		t.Errorf("created_at not RFC3339: %v", b["created_at"])
	}

	m := e.create(tok, `{"url":"https://example.com"}`)
	if v, ok := m["title"]; !ok || v != nil {
		t.Errorf("title should be present and null, got %v (present=%v)", v, ok)
	}
	if tags, ok := m["tags"].([]any); !ok || len(tags) != 0 {
		t.Errorf("tags should be an empty list, got %#v", m["tags"])
	}
}

func TestCreateNormalisesInput(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	b := e.create(tok, `{"url":"  https://go.dev  ","title":"   ","tags":[" go ","go","web"]}`)
	if b["url"] != "https://go.dev" {
		t.Errorf("url not trimmed: %q", b["url"])
	}
	if b["title"] != nil {
		t.Errorf("blank title should become null, got %v", b["title"])
	}
	if tags := b["tags"].([]any); len(tags) != 2 || tags[0] != "go" || tags[1] != "web" {
		t.Errorf("tags should be trimmed and de-duplicated, got %v", tags)
	}
	// title: null and tags: null are accepted as "not given".
	n := e.create(tok, `{"url":"https://a.com","title":null,"tags":null}`)
	if n["title"] != nil || len(n["tags"].([]any)) != 0 {
		t.Errorf("null title/tags: %v", n)
	}
}

func TestCreateValidation(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	long := strings.Repeat("a", 51)
	cases := []struct {
		name, body, field string
	}{
		{"missing url", `{"title":"x"}`, "url"},
		{"empty body", ``, "url"},
		{"empty url", `{"url":""}`, "url"},
		{"url not string", `{"url":123}`, "url"},
		{"url no scheme", `{"url":"example.com"}`, "url"},
		{"url bad scheme", `{"url":"javascript:alert(1)"}`, "url"},
		{"url too long", `{"url":"https://x.com/` + strings.Repeat("a", 2048) + `"}`, "url"},
		{"title not string", `{"url":"https://x.com","title":5}`, "title"},
		{"title too long", `{"url":"https://x.com","title":"` + strings.Repeat("t", 256) + `"}`, "title"},
		{"tags not list", `{"url":"https://x.com","tags":"go"}`, "tags"},
		{"tag not string", `{"url":"https://x.com","tags":[1]}`, "tags.0"},
		{"tag empty", `{"url":"https://x.com","tags":["ok",""]}`, "tags.1"},
		{"tag too long", `{"url":"https://x.com","tags":["` + long + `"]}`, "tags.0"},
		{"too many tags", `{"url":"https://x.com","tags":["1","2","3","4","5","6","7","8","9","10","11","12","13","14","15","16","17","18","19","20","21"]}`, "tags"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := e.do("POST", "/api/bookmarks", tok, c.body)
			if r.status != http.StatusUnprocessableEntity {
				t.Fatalf("status %d, want 422; body %s", r.status, r.raw)
			}
			errs, _ := r.body["errors"].(map[string]any)
			if _, ok := errs[c.field]; !ok {
				t.Errorf("expected error on %q, got %v", c.field, errs)
			}
			if _, ok := r.body["message"].(string); !ok {
				t.Errorf("missing message: %v", r.body)
			}
		})
	}
	if got := e.list(tok, ""); len(got) != 0 {
		t.Errorf("invalid requests must not create bookmarks, found %d", len(got))
	}
}

func TestCreateMalformedJSON(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	for _, body := range []string{`{"url":`, `["https://x.com"]`, `"https://x.com"`} {
		r := e.do("POST", "/api/bookmarks", tok, body)
		if r.status != http.StatusBadRequest {
			t.Errorf("body %q: status %d, want 400", body, r.status)
		}
	}
}

func TestListNewestFirst(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	e.create(tok, `{"url":"https://one.com"}`)
	e.create(tok, `{"url":"https://two.com"}`)
	e.create(tok, `{"url":"https://three.com"}`)
	got := urls(e.list(tok, ""))
	want := []string{"https://three.com", "https://two.com", "https://one.com"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestListNewestFirstWithSameTimestamp(t *testing.T) {
	e := newEnv(t)
	fixed := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	e.store.Now = func() time.Time { return fixed }
	tok := e.userToken("a@example.com")
	e.create(tok, `{"url":"https://one.com"}`)
	e.create(tok, `{"url":"https://two.com"}`)
	if got := urls(e.list(tok, "")); got[0] != "https://two.com" {
		t.Errorf("ties should break by id, newest first: %v", got)
	}
}

func TestListEmptyIsEmptyArray(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	r := e.do("GET", "/api/bookmarks", tok, "")
	if !strings.Contains(r.raw, `"data":[]`) {
		t.Errorf("want empty array, got %s", r.raw)
	}
}

func TestListFilterByTag(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	e.create(tok, `{"url":"https://a.com","tags":["go","web"]}`)
	e.create(tok, `{"url":"https://b.com","tags":["php"]}`)
	e.create(tok, `{"url":"https://c.com","tags":["go"]}`)
	e.create(tok, `{"url":"https://d.com"}`)

	if got := urls(e.list(tok, "?tag=go")); strings.Join(got, ",") != "https://c.com,https://a.com" {
		t.Errorf("tag=go: %v", got)
	}
	// Filtered results still carry all their tags.
	items := e.list(tok, "?tag=web")
	if len(items) != 1 || len(items[0].(map[string]any)["tags"].([]any)) != 2 {
		t.Errorf("tag=web: %v", items)
	}
	if got := e.list(tok, "?tag=nope"); len(got) != 0 {
		t.Errorf("unknown tag should give empty list, got %v", got)
	}
	if got := e.list(tok, "?tag="); len(got) != 4 {
		t.Errorf("empty tag should not filter, got %d", len(got))
	}
	if got := urls(e.list(tok, "?tag=c%2B%2B")); len(got) != 0 {
		t.Errorf("encoded tag: %v", got)
	}
}

func TestUsersAreIsolated(t *testing.T) {
	e := newEnv(t)
	alice := e.userToken("alice@example.com")
	bob := e.userToken("bob@example.com")

	ab := e.create(alice, `{"url":"https://alice.com","tags":["shared"]}`)
	e.create(bob, `{"url":"https://bob.com","tags":["shared"]}`)

	if got := urls(e.list(alice, "")); len(got) != 1 || got[0] != "https://alice.com" {
		t.Errorf("alice sees %v", got)
	}
	if got := urls(e.list(bob, "?tag=shared")); len(got) != 1 || got[0] != "https://bob.com" {
		t.Errorf("bob (filtered) sees %v", got)
	}

	// Bob cannot delete Alice's bookmark, and gets the same 404 as for a
	// bookmark that does not exist.
	id := int(ab["id"].(float64))
	r := e.do("DELETE", "/api/bookmarks/"+itoa(id), bob, "")
	if r.status != http.StatusNotFound {
		t.Errorf("cross-user delete: status %d, want 404", r.status)
	}
	if got := e.list(alice, ""); len(got) != 1 {
		t.Errorf("alice's bookmark was deleted by bob")
	}
}

func TestDeleteBookmark(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	b := e.create(tok, `{"url":"https://a.com","tags":["x"]}`)
	keep := e.create(tok, `{"url":"https://b.com"}`)
	id := itoa(int(b["id"].(float64)))

	r := e.do("DELETE", "/api/bookmarks/"+id, tok, "")
	if r.status != http.StatusNoContent || r.raw != "" {
		t.Fatalf("delete: status %d body %q", r.status, r.raw)
	}
	if got := urls(e.list(tok, "")); len(got) != 1 || got[0] != keep["url"] {
		t.Errorf("after delete: %v", got)
	}
	// Second delete is a 404.
	if r := e.do("DELETE", "/api/bookmarks/"+id, tok, ""); r.status != http.StatusNotFound {
		t.Errorf("repeat delete: %d", r.status)
	}
	// Tags were removed with the bookmark.
	var n int
	e.db.QueryRow(`SELECT COUNT(*) FROM bookmark_tags`).Scan(&n)
	if n != 0 {
		t.Errorf("orphaned tags: %d", n)
	}
}

func TestDeleteInvalidIDs(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	for _, id := range []string{"abc", "0", "-1", "999", "1.5", "99999999999999999999"} {
		if r := e.do("DELETE", "/api/bookmarks/"+id, tok, ""); r.status != http.StatusNotFound {
			t.Errorf("id %q: status %d, want 404", id, r.status)
		}
	}
}

func TestUnknownRoutesAndMethodsAreJSON(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	r := e.do("GET", "/nope", tok, "")
	if r.status != http.StatusNotFound || r.body["message"] == nil {
		t.Errorf("unknown route: %d %s", r.status, r.raw)
	}
	r = e.do("PUT", "/api/bookmarks", tok, "")
	if r.status != http.StatusMethodNotAllowed || r.body["message"] == nil {
		t.Errorf("PUT collection: %d %s", r.status, r.raw)
	}
	r = e.do("GET", "/api/bookmarks/1", tok, "")
	if r.status != http.StatusMethodNotAllowed {
		t.Errorf("GET item: %d %s", r.status, r.raw)
	}
}

func TestTokenIsStoredHashed(t *testing.T) {
	e := newEnv(t)
	tok := e.userToken("a@example.com")
	var stored string
	e.db.QueryRow(`SELECT token_hash FROM api_tokens`).Scan(&stored)
	if stored == tok || strings.Contains(stored, tok) {
		t.Error("plain token stored in database")
	}
	if stored != hashToken(tok) {
		t.Error("stored hash does not match")
	}
}

func itoa(i int) string { return strconv.Itoa(i) }
