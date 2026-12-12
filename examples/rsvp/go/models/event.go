package models

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Event struct {
	ID          int64
	UserID      int64
	Slug        string // random; the public link uses it, never the id
	Title       string
	Date        time.Time
	Location    string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Rsvps       []Rsvp // loaded by EventsForUser and FindEventWithRsvps
}

const eventColumns = "id, user_id, slug, title, date, location, COALESCE(description, ''), created_at, updated_at"

func scanEvent(row interface{ Scan(...any) error }) (*Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.UserID, &e.Slug, &e.Title, &e.Date, &e.Location, &e.Description, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// DateString is the event's date as YYYY-MM-DD.
func (e Event) DateString() string { return e.Date.Format(time.DateOnly) }

// Count is how many guests answered yes or no.
func (e Event) Count(response string) int {
	n := 0
	for _, r := range e.Rsvps {
		if r.Response == response {
			n++
		}
	}
	return n
}

type EventFields struct {
	Title, Date, Location, Description string
}

// CreateEvent stores an event for userID with a fresh random slug.
func CreateEvent(ctx context.Context, db *sql.DB, userID int64, slug string, f EventFields, now time.Time) (*Event, error) {
	return scanEvent(db.QueryRowContext(ctx, `INSERT INTO events (user_id, slug, title, date, location, description, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $7) RETURNING `+eventColumns,
		userID, slug, f.Title, f.Date, f.Location, f.Description, now))
}

// FindEvent returns the event with id, or nil.
func FindEvent(ctx context.Context, db *sql.DB, id int64) (*Event, error) {
	return scanEvent(db.QueryRowContext(ctx, "SELECT "+eventColumns+" FROM events WHERE id = $1", id))
}

// FindEventBySlug returns the event with that public slug, or nil.
func FindEventBySlug(ctx context.Context, db *sql.DB, slug string) (*Event, error) {
	return scanEvent(db.QueryRowContext(ctx, "SELECT "+eventColumns+" FROM events WHERE slug = $1", slug))
}

// EventsForUser lists a user's events, soonest date first, each with its RSVPs.
func EventsForUser(ctx context.Context, db *sql.DB, userID int64) ([]*Event, error) {
	rows, err := db.QueryContext(ctx, "SELECT "+eventColumns+" FROM events WHERE user_id = $1 ORDER BY date, id", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*Event
	byID := map[int64]*Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
		byID[e.ID] = e
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rsvps, err := rsvpsWhere(ctx, db, "event_id IN (SELECT id FROM events WHERE user_id = $1)", userID)
	for _, r := range rsvps {
		if e := byID[r.EventID]; e != nil {
			e.Rsvps = append(e.Rsvps, r)
		}
	}
	return list, err
}

// LoadRsvps fills e.Rsvps.
func (e *Event) LoadRsvps(ctx context.Context, db *sql.DB) (err error) {
	e.Rsvps, err = rsvpsWhere(ctx, db, "event_id = $1", e.ID)
	return err
}
