package feature

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"app/tests"
)

func TestIndexIsEmptyForANewUser(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	a.Request("GET", "/api/bookmarks", nil, tok).ExpectBody(t, 200, `{"data":[]}`)
}

func TestStoreReturnsTheRecordWithFieldsInOrder(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	res := a.Request("POST", "/api/bookmarks", map[string]any{
		"url": "  https://example.com/a?b=c  ", "title": " Example ", "tags": []any{"go", " news "},
	}, tok).Expect(t, 201)
	want := regexp.MustCompile(`^\{"data":\{"id":\d+,"url":"https://example.com/a\?b=c","title":"Example","tags":\["go","news"\],"created_at":"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.000000Z"\}\}\n$`)
	if !want.MatchString(res.Body) {
		t.Fatalf("body %s", res.Body)
	}
}

func TestStoreWithOnlyAURLHasNullTitleAndEmptyTags(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	for _, body := range []any{
		map[string]any{"url": "https://example.com"},
		map[string]any{"url": "https://example.com", "title": "", "tags": []any{}},
		map[string]any{"url": "https://example.com", "title": nil, "tags": nil},
		map[string]any{"url": "https://example.com", "title": []any{}},
	} {
		data := a.Request("POST", "/api/bookmarks", body, tok).Expect(t, 201).JSON(t)["data"].(map[string]any)
		if data["title"] != nil || fmt.Sprint(data["tags"]) != "[]" {
			t.Fatalf("got %v for %v", data, body)
		}
	}
}

func TestJSONOutputWritesCharactersAsThemselves(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	res := a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://example.com/x", "title": "a<b>&c é"}, tok).Expect(t, 201)
	if !strings.Contains(res.Body, `"url":"https://example.com/x","title":"a<b>&c é"`) {
		t.Fatalf("body %s", res.Body)
	}
}

func TestIndexIsNewestFirstAndFiltersByTag(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://one.test", "tags": []any{"go"}}, tok).Expect(t, 201)
	a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://two.test", "tags": []any{"rust", "a;b"}}, tok).Expect(t, 201)
	a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://three.test", "tags": []any{"go"}}, tok).Expect(t, 201)

	urls := func(path string) string {
		var out []string
		for _, b := range a.Request("GET", path, nil, tok).Expect(t, 200).JSON(t)["data"].([]any) {
			out = append(out, b.(map[string]any)["url"].(string))
		}
		return strings.Join(out, " ")
	}
	cases := map[string]string{
		"/api/bookmarks":                  "https://three.test https://two.test https://one.test",
		"/api/bookmarks?tag=go":           "https://three.test https://one.test",
		"/api/bookmarks?tag=+go+":         "https://three.test https://one.test",
		"/api/bookmarks?tag=":             "https://three.test https://two.test https://one.test",
		"/api/bookmarks?tag=a;b":          "https://two.test",
		"/api/bookmarks?tag=go&tag=rust":  "https://two.test",
		"/api/bookmarks?tag=Go":           "",
		"/api/bookmarks?tag=nothing":      "",
		"/api/bookmarks?other=1&tag=rust": "https://two.test",
	}
	for path, want := range cases {
		if got := urls(path); got != want {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
}

func TestTagFilterIsValidated(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	a.Request("GET", "/api/bookmarks?tag[]=go", nil, tok).ExpectBody(t, 422,
		`{"message":"The tag field must be a string.","errors":{"tag":["The tag field must be a string."]}}`)
	a.Request("GET", "/api/bookmarks?tag="+strings.Repeat("x", 51), nil, tok).ExpectBody(t, 422,
		`{"message":"The tag field must not be greater than 50 characters.","errors":{"tag":["The tag field must not be greater than 50 characters."]}}`)
}

func TestUsersNeverSeeOrDeleteEachOthersBookmarks(t *testing.T) {
	a := tests.Setup(t)
	ann := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	bob := a.ActingAs(a.CreateUser("bob@example.com", "Bob"))
	id := a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://ann.test", "tags": []any{"x"}}, ann).
		Expect(t, 201).JSON(t)["data"].(map[string]any)["id"]

	a.Request("GET", "/api/bookmarks", nil, bob).ExpectBody(t, 200, `{"data":[]}`)
	a.Request("GET", "/api/bookmarks?tag=x", nil, bob).ExpectBody(t, 200, `{"data":[]}`)
	a.Request("DELETE", fmt.Sprintf("/api/bookmarks/%v", id), nil, bob).ExpectBody(t, 404, `{"message":"Not Found"}`)
	if n := len(a.Request("GET", "/api/bookmarks", nil, ann).JSON(t)["data"].([]any)); n != 1 {
		t.Fatalf("ann has %d bookmarks after bob's delete, want 1", n)
	}
}

func TestDestroy(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	id := a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://ann.test"}, tok).
		Expect(t, 201).JSON(t)["data"].(map[string]any)["id"]

	res := a.Request("DELETE", fmt.Sprintf("/api/bookmarks/00%v/", id), nil, tok).Expect(t, 204)
	if res.Body != "" {
		t.Fatalf("204 with body %q", res.Body)
	}
	a.Request("DELETE", fmt.Sprintf("/api/bookmarks/%v", id), nil, tok).ExpectBody(t, 404, `{"message":"Not Found"}`)
	a.Request("GET", "/api/bookmarks", nil, tok).ExpectBody(t, 200, `{"data":[]}`)
}

func TestBadIDsAre404(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	for _, id := range []string{"abc", "+5", "-1", "%205", "5.0", "0x5", "99999999999999999999", "9223372036854775808", "123"} {
		a.Request("DELETE", "/api/bookmarks/"+id, nil, tok).ExpectBody(t, 404, `{"message":"Not Found"}`)
	}
}

func TestStoreValidation(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	long := "https://example.com/" + strings.Repeat("a", 2048)
	cases := []struct {
		body any
		want string
	}{
		{map[string]any{}, `{"message":"The url field is required.","errors":{"url":["The url field is required."]}}`},
		{map[string]any{"url": "   "}, `{"message":"The url field is required.","errors":{"url":["The url field is required."]}}`},
		{map[string]any{"url": 5}, `{"message":"The url field must be a string.","errors":{"url":["The url field must be a string."]}}`},
		{map[string]any{"url": []any{"https://a.test"}}, `{"message":"The url field must be a string.","errors":{"url":["The url field must be a string."]}}`},
		{map[string]any{"url": "not a url"}, `{"message":"The url field must be a valid URL.","errors":{"url":["The url field must be a valid URL."]}}`},
		{map[string]any{"url": long + " x"}, `{"message":"The url field must be a valid URL. (and 1 more error)","errors":{"url":["The url field must be a valid URL.","The url field must not be greater than 2048 characters."]}}`},
		{map[string]any{"url": "https://a.test", "title": strings.Repeat("é", 256)}, `{"message":"The title field must not be greater than 255 characters.","errors":{"title":["The title field must not be greater than 255 characters."]}}`},
		{map[string]any{"url": "https://a.test", "title": true}, `{"message":"The title field must be a string.","errors":{"title":["The title field must be a string."]}}`},
		{map[string]any{"url": "https://a.test", "tags": "go"}, `{"message":"The tags field must be an array.","errors":{"tags":["The tags field must be an array."]}}`},
		{map[string]any{"url": "https://a.test", "tags": map[string]any{"0": "go"}}, `{"message":"The tags field must be an array.","errors":{"tags":["The tags field must be an array."]}}`},
		{map[string]any{"url": "https://a.test", "tags": map[string]any{}}, `{"message":"The tags field must be an array.","errors":{"tags":["The tags field must be an array."]}}`},
		{map[string]any{"url": "https://a.test", "tags": []any{"go", " ", 3, nil, strings.Repeat("x", 51)}},
			`{"message":"The tags.1 field is required. (and 3 more errors)","errors":{"tags.1":["The tags.1 field is required."],"tags.2":["The tags.2 field must be a string."],"tags.3":["The tags.3 field is required."],"tags.4":["The tags.4 field must not be greater than 50 characters."]}}`},
		{map[string]any{"title": 1, "tags": 2},
			`{"message":"The url field is required. (and 2 more errors)","errors":{"url":["The url field is required."],"title":["The title field must be a string."],"tags":["The tags field must be an array."]}}`},
	}
	for _, c := range cases {
		a.Request("POST", "/api/bookmarks", c.body, tok).ExpectBody(t, 422, c.want)
	}

	tags := make([]any, 21)
	for i := range tags {
		tags[i] = "t"
	}
	tags[20] = ""
	a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://a.test", "tags": tags}, tok).ExpectBody(t, 422,
		`{"message":"The tags field must not have more than 20 items. (and 1 more error)","errors":{"tags":["The tags field must not have more than 20 items."],"tags.20":["The tags.20 field is required."]}}`)
	tags[20] = "t"
	a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://a.test", "tags": tags[:20]}, tok).Expect(t, 201)
}

func TestNonObjectOrNonJSONBodiesAreEmptyInput(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	required := `{"message":"The url field is required.","errors":{"url":["The url field is required."]}}`
	for _, body := range []string{"", "   ", "[1,2]", `"https://a.test"`, "null", "5"} {
		a.Request("POST", "/api/bookmarks", body, tok).ExpectBody(t, 422, required)
	}
	// A form post: this app has no forms, so the body is empty input.
	a.Request("POST", "/api/bookmarks", "url=https%3A%2F%2Fa.test", tok, "Content-Type", "application/x-www-form-urlencoded").
		ExpectBody(t, 422, required)
}

func TestTagsAreStoredAsAJSONList(t *testing.T) {
	a := tests.Setup(t)
	tok := a.ActingAs(a.CreateUser("ann@example.com", "Ann"))
	a.Request("POST", "/api/bookmarks", map[string]any{"url": "https://a.test", "tags": []any{"x", "y"}}, tok).Expect(t, 201)
	var kind string
	if err := a.DB.QueryRow(context.Background(), "SELECT jsonb_typeof(tags) FROM bookmarks").Scan(&kind); err != nil || kind != "array" {
		t.Fatalf("tags column holds %q (%v)", kind, err)
	}
	_, err := a.DB.Exec(context.Background(), `UPDATE bookmarks SET tags = '"x"'`)
	if err == nil {
		t.Fatal("the schema accepted a tags value that isn't a list")
	}
	a.DB.Exec(context.Background(), `UPDATE bookmarks SET tags = '[1]'`)
	a.Request("GET", "/api/bookmarks", nil, tok).ExpectBody(t, http.StatusInternalServerError, `{"message":"Server Error"}`)
	if !strings.Contains(a.Log.String(), "tags are not a list of strings") {
		t.Fatalf("expected a logged error, got %q", a.Log.String())
	}
}
