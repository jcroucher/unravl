// Package rsvps is the guests' side: an event's public page and its RSVP form. No login.
package rsvps

import (
	"errors"
	"log"
	"net/http"
	"regexp"

	"app/handlers"
	"app/mail"
	"app/models"
	"app/support"
)

type Controller struct {
	*handlers.Base
	Mailer *mail.Mailer
	AppURL string
	Log    *log.Logger
}

var slugFormat = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (c *Controller) event(r *http.Request) (*models.Event, error) {
	slug := r.PathValue("slug")
	if !slugFormat.MatchString(slug) {
		return nil, support.Abort(http.StatusNotFound)
	}
	db, err := c.DB.Get()
	if err != nil {
		return nil, err
	}
	e, err := models.FindEventBySlug(r.Context(), db, slug)
	if err == nil && e == nil {
		err = support.Abort(http.StatusNotFound)
	}
	return e, err
}

// Create is GET /e/{slug}: the event's public page with the RSVP form.
func (c *Controller) Create(w http.ResponseWriter, r *http.Request) error {
	e, err := c.event(r)
	if err != nil {
		return err
	}
	return c.Render(w, r, "rsvps.create", map[string]any{"Event": e})
}

// Store is POST /e/{slug}/rsvps (throttled per IP). It only ever creates: a second answer from
// the same email is a validation error, never an update. The email goes to the organiser.
func (c *Controller) Store(w http.ResponseWriter, r *http.Request) error {
	e, err := c.event(r)
	if err != nil {
		return err
	}
	back := "/e/" + e.Slug
	v := support.Validate(support.InputFrom(r.Context()))
	name := v.Field("name").Required().Max(255).Value()
	email := v.Field("email").Required().Email().Max(255).Value()
	response := v.Field("response").Required().In("yes", "no").Value()
	if v.Fails() {
		return &support.ValidationError{Errors: v.Errors, Back: back}
	}
	db, err := c.DB.Get()
	if err != nil {
		return err
	}
	rsvp, err := models.CreateRsvp(r.Context(), db, e.ID, name, email, response, c.Now().UTC())
	if errors.Is(err, models.ErrAlreadyResponded) {
		v.Errors.Add("email", "The email has already responded to this event.")
		return &support.ValidationError{Errors: v.Errors, Back: back}
	}
	if err != nil {
		return err
	}
	organiser, err := models.FindUser(r.Context(), db, e.UserID)
	if err != nil {
		return err
	}
	// The mail is a side effect: a failed send is logged and the guest's answer still counts.
	if err := c.Mailer.Send(mail.RsvpReceived(organiser, e, rsvp, c.AppURL)); err != nil {
		c.Log.Printf("ERROR sending rsvp-received mail: %s", support.Redact(err.Error()))
	}
	support.SessionFrom(r).Flash("status", "Thank you, your answer has been sent to the organiser.")
	support.Redirect(w, r, back)
	return nil
}
