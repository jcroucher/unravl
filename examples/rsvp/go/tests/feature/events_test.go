package feature

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/models"
	"app/tests"
)

func eventForm(title string) url.Values {
	return url.Values{"title": {title}, "date": {"2027-03-14"}, "location": {"The Hall"}, "description": {"Bring a plate."}}
}

func TestWelcomePage(t *testing.T) {
	a := tests.New(t)
	res := a.Client().Get("/")
	tests.Status(t, res, 200)
	tests.Contains(t, res.Body.String(), "Register", "Log in")
}

func TestCreateEventAndListIt(t *testing.T) {
	a := tests.New(t)
	u := a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.ActingAs(u, "password123")
	tests.Status(t, c.Get("/events/create"), 200)

	res := c.Post("/events", eventForm("Picnic"))
	tests.Status(t, res, 302)
	loc := res.Header().Get("Location")
	if !strings.HasPrefix(loc, "/events/") {
		t.Fatalf("Location %q", loc)
	}
	page := c.Follow(res).Body.String()
	tests.Contains(t, page, "Picnic", "2027-03-14", "The Hall", "Bring a plate.", "Event created.", "No answers yet.")

	db, _ := a.DB.Get()
	e, _ := models.FindEvent(context.Background(), db, mustID(t, loc))
	if len(e.Slug) != 32 || strings.Contains(page, "/e/"+strconv.FormatInt(e.ID, 10)) {
		t.Errorf("public link should use a random slug, got %q", e.Slug)
	}
	tests.Contains(t, page, "http://rsvp.test/e/"+e.Slug)

	models.CreateRsvp(context.Background(), db, e.ID, "Bob", "bob@example.com", "yes", time.Now().UTC())
	res = c.Get("/events")
	tests.Status(t, res, 200)
	tests.Contains(t, res.Body.String(), "Picnic", "Bob", "bob@example.com", "1 yes, 0 no")
}

func TestEventValidation(t *testing.T) {
	a := tests.New(t)
	u := a.CreateUser("Ann", "ann@example.com", "password123")
	c := a.ActingAs(u, "password123")
	res := c.Post("/events", url.Values{"title": {strings.Repeat("x", 256)}, "date": {"2027-02-30"}, "location": {"  "}})
	tests.Status(t, res, 302)
	if res.Header().Get("Location") != "/events/create" {
		t.Fatalf("Location %q", res.Header().Get("Location"))
	}
	tests.Contains(t, c.Follow(res).Body.String(),
		"The title field must not be greater than 255 characters.",
		"The date field must be a valid date.",
		"The location field is required.")

	res = c.Post("/events", url.Values{"date": {"0000-01-01"}, "description": {strings.Repeat("y", 5001)}}, "Accept", "application/json")
	tests.Status(t, res, 422)
	want := `{"message":"The title field is required. (and 3 more errors)","errors":{"title":["The title field is required."],"date":["The date field must be a valid date."],"location":["The location field is required."],"description":["The description field must not be greater than 5000 characters."]}}`
	if res.Body.String() != want {
		t.Errorf("422 body %s", res.Body.String())
	}
}

func TestOrganisersOnlySeeTheirOwnEvents(t *testing.T) {
	a := tests.New(t)
	ann := a.CreateUser("Ann", "ann@example.com", "password123")
	bob := a.CreateUser("Bob", "bob@example.com", "password123")
	annC := a.ActingAs(ann, "password123")
	res := annC.Post("/events", eventForm("Ann's secret party"))
	loc := res.Header().Get("Location")

	bobC := a.ActingAs(bob, "password123")
	tests.Status(t, bobC.Get(loc), 404)
	if strings.Contains(bobC.Get("/events").Body.String(), "secret party") {
		t.Error("Bob sees Ann's event")
	}
	tests.Status(t, annC.Get(loc), 200)
	tests.Status(t, annC.Get("/events/999999"), 404)
}

func TestUserTextIsEscaped(t *testing.T) {
	a := tests.New(t)
	u := a.CreateUser(`<i>Ann</i>`, "ann@example.com", "password123")
	c := a.ActingAs(u, "password123")
	form := url.Values{"title": {`<script>alert(1)</script>`}, "date": {"2027-03-14"}, "location": {`"><img src=x>`}, "description": {`<b>bold</b>`}}
	res := c.Post("/events", form)
	loc := res.Header().Get("Location")
	db, _ := a.DB.Get()
	e, _ := models.FindEvent(context.Background(), db, mustID(t, loc))
	models.CreateRsvp(context.Background(), db, e.ID, `<script>guest()</script>`, "g@example.com", "no", time.Now().UTC())

	for _, page := range []string{c.Get(loc).Body.String(), c.Get("/events").Body.String(), a.Client().Get("/e/" + e.Slug).Body.String()} {
		for _, raw := range []string{"<script>alert(1)</script>", `"><img src=x>`, "<b>bold</b>", "<i>Ann</i>", "<script>guest()"} {
			if strings.Contains(page, raw) {
				t.Errorf("unescaped %q in page", raw)
			}
		}
		tests.Contains(t, page, "&lt;script&gt;alert(1)&lt;/script&gt;")
	}
}

func mustID(t *testing.T, loc string) int64 {
	t.Helper()
	id, err := strconv.ParseInt(strings.TrimPrefix(loc, "/events/"), 10, 64)
	if err != nil {
		t.Fatalf("bad event location %q", loc)
	}
	return id
}
