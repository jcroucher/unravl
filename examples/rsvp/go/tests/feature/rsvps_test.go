package feature

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"app/models"
	"app/tests"
)

// organiserWithEvent creates Ann and her event, returning the event.
func organiserWithEvent(t *testing.T, a *tests.TestApp, title string) *models.Event {
	t.Helper()
	u := a.CreateUser("Ann Organiser", "ann@example.com", "password123")
	db, _ := a.DB.Get()
	e, err := models.CreateEvent(context.Background(), db, u.ID, strings.Repeat("ab", 16),
		models.EventFields{Title: title, Date: "2027-03-14", Location: "The Hall"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func rsvpForm(name, email, response string) url.Values {
	return url.Values{"name": {name}, "email": {email}, "response": {response}}
}

func TestPublicEventPage(t *testing.T) {
	a := tests.New(t)
	e := organiserWithEvent(t, a, "Picnic")
	c := a.Client()
	res := c.Get("/e/" + e.Slug)
	tests.Status(t, res, 200)
	tests.Contains(t, res.Body.String(), "Picnic", "2027-03-14", "The Hall", `name="_token" value="`+c.Token()+`"`, `action="/e/`+e.Slug+`/rsvps"`)
	tests.Status(t, c.Get("/e/"+strings.Repeat("cd", 16)), 404)
	tests.Status(t, c.Get("/e/1"), 404)
	tests.Status(t, c.Post("/e/"+strings.Repeat("cd", 16)+"/rsvps", rsvpForm("Bob", "bob@example.com", "yes")), 404)
}

func TestGuestRsvpsAndTheOrganiserIsEmailed(t *testing.T) {
	a := tests.New(t)
	e := organiserWithEvent(t, a, "Picnic")
	c := a.Client()
	res := c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Bob Guest", " Bob@Example.com ", "yes"))
	tests.Status(t, res, 302)
	if res.Header().Get("Location") != "/e/"+e.Slug {
		t.Fatalf("Location %q", res.Header().Get("Location"))
	}
	tests.Contains(t, c.Follow(res).Body.String(), "Thank you, your answer has been sent to the organiser.")

	db, _ := a.DB.Get()
	e.LoadRsvps(context.Background(), db)
	if len(e.Rsvps) != 1 || e.Rsvps[0].Email != "bob@example.com" || e.Rsvps[0].Response != "yes" {
		t.Fatalf("rsvps %+v", e.Rsvps)
	}
	if len(a.Mailer.Sent) != 1 {
		t.Fatalf("%d mails sent", len(a.Mailer.Sent))
	}
	m := a.Mailer.Sent[0]
	if m.To.Address != "ann@example.com" {
		t.Errorf("mail went to %q, want the organiser", m.To.Address)
	}
	if m.Subject != "New RSVP (yes) for Picnic" {
		t.Errorf("subject %q", m.Subject)
	}
	tests.Contains(t, m.Text, "Bob Guest (bob@example.com) is coming to Picnic on 2027-03-14.", "http://rsvp.test/events/")

	c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Cy", "cy@example.com", "no"))
	if len(a.Mailer.Sent) != 2 || a.Mailer.Sent[1].To.Address != "ann@example.com" || !strings.Contains(a.Mailer.Sent[1].Text, "can't come") {
		t.Errorf("second mail %+v", a.Mailer.Sent)
	}
}

func TestRsvpValidation(t *testing.T) {
	a := tests.New(t)
	e := organiserWithEvent(t, a, "Picnic")
	c := a.Client()
	res := c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("", "nope", "maybe"))
	tests.Status(t, res, 302)
	page := c.Follow(res).Body.String()
	tests.Contains(t, page, "The name field is required.", "The email field must be a valid email address.", "The selected response is invalid.", `value="nope"`)
	if len(a.Mailer.Sent) != 0 {
		t.Error("mail sent for an invalid RSVP")
	}
}

func TestASecondRsvpWithTheSameEmailDoesNotOverwrite(t *testing.T) {
	a := tests.New(t)
	e := organiserWithEvent(t, a, "Picnic")
	c := a.Client()
	tests.Status(t, c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Bob", "bob@example.com", "yes")), 302)
	res := c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Mallory", "BOB@example.com", "no"), "Accept", "application/json")
	tests.Status(t, res, 422)
	tests.Contains(t, res.Body.String(), "The email has already responded to this event.")
	db, _ := a.DB.Get()
	e.LoadRsvps(context.Background(), db)
	if len(e.Rsvps) != 1 || e.Rsvps[0].Name != "Bob" || e.Rsvps[0].Response != "yes" {
		t.Errorf("first answer changed: %+v", e.Rsvps)
	}
	if len(a.Mailer.Sent) != 1 {
		t.Errorf("%d mails", len(a.Mailer.Sent))
	}
}

func TestRsvpNeedsTheCsrfToken(t *testing.T) {
	a := tests.New(t)
	e := organiserWithEvent(t, a, "Picnic")
	res := a.Client().PostRaw("/e/"+e.Slug+"/rsvps", rsvpForm("Bob", "bob@example.com", "yes").Encode())
	tests.Status(t, res, 403)
	if res.Header().Get("X-CSRF-Error") != "token-mismatch" {
		t.Error("missing X-CSRF-Error")
	}
}

func TestRsvpsAreThrottledPerIP(t *testing.T) {
	a := tests.New(t)
	e := organiserWithEvent(t, a, "Picnic")
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	a.Now = func() time.Time { return now }
	c := a.Client()
	for i := 0; i < 10; i++ {
		res := c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Guest", "g"+string(rune('a'+i))+"@example.com", "yes"))
		tests.Status(t, res, 302)
	}
	res := c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Guest", "late@example.com", "yes"))
	tests.Status(t, res, 429)
	if ra := res.Header().Get("Retry-After"); ra != "60" {
		t.Errorf("Retry-After %q", ra)
	}
	tests.Contains(t, res.Body.String(), "Too many requests")
	if len(a.Mailer.Sent) != 10 {
		t.Errorf("%d mails", len(a.Mailer.Sent))
	}
	// Another IP has its own budget; the window resets after a minute.
	other := a.Client()
	other.IP = "198.51.100.9"
	tests.Status(t, other.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Other", "other@example.com", "no")), 302)
	now = now.Add(61 * time.Second)
	tests.Status(t, c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Guest", "late@example.com", "yes")), 302)
}

func TestThrottleUsesTheLastForwardedForOnLaravelCloud(t *testing.T) {
	a := tests.New(t, map[string]string{"LARAVEL_CLOUD": "1"})
	e := organiserWithEvent(t, a, "Picnic")
	c := a.Client()
	for i := 0; i < 10; i++ {
		res := c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("G", "g"+string(rune('a'+i))+"@example.com", "yes"), "X-Forwarded-For", "6.6.6.6, 203.0.113.5")
		tests.Status(t, res, 302)
	}
	// A spoofed first entry doesn't buy a new budget: the proxy's last entry counts.
	res := c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("G", "z@example.com", "yes"), "X-Forwarded-For", "7.7.7.7, 203.0.113.5")
	tests.Status(t, res, 429)
	tests.Status(t, c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("G", "y@example.com", "yes"), "X-Forwarded-For", "203.0.113.6"), 302)
}

func TestAFailingMailTransportDoesNotBreakTheRsvp(t *testing.T) {
	a := tests.New(t, map[string]string{"MAIL_DSN": "smtp://user:mailpass@127.0.0.1:1"})
	e := organiserWithEvent(t, a, "Picnic")
	c := a.Client()
	res := c.Post("/e/"+e.Slug+"/rsvps", rsvpForm("Bob", "bob@example.com", "yes"))
	tests.Status(t, res, 302)
	db, _ := a.DB.Get()
	e.LoadRsvps(context.Background(), db)
	if len(e.Rsvps) != 1 {
		t.Error("the RSVP was not stored")
	}
	tests.Contains(t, a.Logs.String(), "ERROR sending rsvp-received mail")
	if strings.Contains(a.Logs.String(), "mailpass") {
		t.Error("mail password logged")
	}
}
