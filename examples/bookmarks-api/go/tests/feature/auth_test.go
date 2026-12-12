package feature

import (
	"context"
	"strings"
	"testing"

	"app/models"
	"app/tests"
)

const unauthenticated = `{"message":"Unauthenticated."}`

func TestEveryRouteNeedsAToken(t *testing.T) {
	a := tests.Setup(t)
	a.Request("GET", "/api/bookmarks", nil, "").ExpectBody(t, 401, unauthenticated)
	a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://a.test"}, "").ExpectBody(t, 401, unauthenticated)
	a.Request("DELETE", "/api/bookmarks/1", nil, "").ExpectBody(t, 401, unauthenticated)
	a.Request("HEAD", "/api/bookmarks", nil, "").Expect(t, 401)
}

func TestBadTokensAre401(t *testing.T) {
	a := tests.Setup(t)
	good := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	id, secret, _ := strings.Cut(good, "|")
	for _, header := range []string{
		"",
		"Basic " + good,
		"Bearer",
		"Bearer ",
		"Bearer " + secret,     // no |
		"Bearer abc|" + secret, // non-numeric id
		"Bearer 999|" + secret, // unknown id
		"Bearer " + id + "|" + strings.Repeat("0", 64), // wrong secret
		"Bearer " + id + "|" + secret[:63],             // wrong length
		"Bearer " + id + "|" + strings.ToUpper(secret),
		"Bearer " + good + ",x",
		"Bearer " + good + " x",
		"Bearer 99999999999999999999|" + secret,
		"Basic x, Bearer " + good,
	} {
		a.Request("GET", "/api/bookmarks", nil, "", "Authorization", header).ExpectBody(t, 401, unauthenticated)
	}
}

func TestBearerInAnyCaseAndExtraSpaces(t *testing.T) {
	a := tests.Setup(t)
	good := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	for _, header := range []string{"Bearer " + good, "bearer " + good, "BEARER " + good, "Bearer  " + good, " Bearer " + good + " "} {
		a.Request("GET", "/api/bookmarks", nil, "", "Authorization", header).Expect(t, 200)
	}
}

func TestTokenIsStoredHashedAndLastUsedIsRecorded(t *testing.T) {
	a := tests.Setup(t)
	good := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	_, secret, _ := strings.Cut(good, "|")
	var stored string
	var used bool
	a.DB.QueryRow(context.Background(), "SELECT token, last_used_at IS NOT NULL FROM personal_access_tokens").Scan(&stored, &used)
	if stored != models.HashToken(secret) || strings.Contains(stored, secret) || used {
		t.Fatalf("stored %q, used %v", stored, used)
	}
	a.Request("GET", "/api/bookmarks", nil, good).Expect(t, 200)
	a.DB.QueryRow(context.Background(), "SELECT last_used_at IS NOT NULL FROM personal_access_tokens").Scan(&used)
	if !used {
		t.Fatal("last_used_at was not set")
	}
}

func TestDeletedUsersTokenIs401(t *testing.T) {
	a := tests.Setup(t)
	u := a.CreateUser("ann@example.com", "Ann")
	good := a.ActingAs(u)
	a.DB.Exec(context.Background(), "DELETE FROM users WHERE id = $1", u.ID)
	a.Request("GET", "/api/bookmarks", nil, good).ExpectBody(t, 401, unauthenticated)
}

func TestMalformedTokenIsRejectedWithoutTheDatabase(t *testing.T) {
	a := tests.New(t, tests.Env("DATABASE_URL", "postgres://u:p@127.0.0.1:1/nothing_test?connect_timeout=1"))
	a.Request("GET", "/api/bookmarks", nil, "1|short").ExpectBody(t, 401, unauthenticated)
	a.Request("GET", "/api/bookmarks", nil, "").ExpectBody(t, 401, unauthenticated)
}
