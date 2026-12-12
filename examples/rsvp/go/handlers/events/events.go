// Package events is the organiser's side: their events and who has answered.
package events

import (
	"net/http"
	"strconv"

	"app/handlers"
	"app/middleware"
	"app/models"
	"app/support"
)

type Controller struct {
	*handlers.Base
	AppURL string // for the public link shown to the organiser
}

// Index is GET /events: the user's own events with their RSVPs.
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	db, err := c.DB.Get()
	if err != nil {
		return err
	}
	list, err := models.EventsForUser(r.Context(), db, middleware.UserFrom(r).ID)
	if err != nil {
		return err
	}
	return c.Render(w, r, "events.index", map[string]any{"Events": list, "AppURL": c.AppURL})
}

// Create is GET /events/create.
func (c *Controller) Create(w http.ResponseWriter, r *http.Request) error {
	return c.Render(w, r, "events.create", nil)
}

// Store is POST /events.
func (c *Controller) Store(w http.ResponseWriter, r *http.Request) error {
	v := support.Validate(support.InputFrom(r.Context()))
	f := models.EventFields{
		Title:       v.Field("title").Required().Max(255).Value(),
		Date:        v.Field("date").Required().Date().Value(),
		Location:    v.Field("location").Required().Max(255).Value(),
		Description: v.Field("description").Max(5000).Value(),
	}
	if v.Fails() {
		return &support.ValidationError{Errors: v.Errors, Back: "/events/create"}
	}
	db, err := c.DB.Get()
	if err != nil {
		return err
	}
	e, err := models.CreateEvent(r.Context(), db, middleware.UserFrom(r).ID, support.RandomHex(16), f, c.Now().UTC())
	if err != nil {
		return err
	}
	support.SessionFrom(r).Flash("status", "Event created. Share its link with your guests.")
	support.Redirect(w, r, "/events/"+strconv.FormatInt(e.ID, 10))
	return nil
}

// Show is GET /events/{id}: only for its organiser; anyone else gets a 404 (its existence is
// private).
func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	id, err := handlers.ID(r, "id")
	if err != nil {
		return err
	}
	db, err := c.DB.Get()
	if err != nil {
		return err
	}
	e, err := models.FindEvent(r.Context(), db, id)
	if err != nil {
		return err
	}
	if e == nil || e.UserID != middleware.UserFrom(r).ID {
		return support.Abort(http.StatusNotFound)
	}
	if err := e.LoadRsvps(r.Context(), db); err != nil {
		return err
	}
	return c.Render(w, r, "events.show", map[string]any{"Event": e, "AppURL": c.AppURL})
}
