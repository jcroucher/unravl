package models

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Rsvp struct {
	ID        int64
	EventID   int64
	Name      string
	Email     string
	Response  string // "yes" or "no"
	CreatedAt time.Time
	UpdatedAt time.Time
}

const rsvpColumns = "id, event_id, name, email, response, created_at, updated_at"

// rsvpsWhere lists RSVPs matching a condition written in code (never from input), oldest first.
func rsvpsWhere(ctx context.Context, db *sql.DB, cond string, args ...any) ([]Rsvp, error) {
	rows, err := db.QueryContext(ctx, "SELECT "+rsvpColumns+" FROM rsvps WHERE "+cond+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Rsvp
	for rows.Next() {
		var r Rsvp
		if err := rows.Scan(&r.ID, &r.EventID, &r.Name, &r.Email, &r.Response, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// ErrAlreadyResponded is returned by CreateRsvp when that email already answered for the event.
// A second answer never overwrites the first: the email typed into a public form is no proof.
var ErrAlreadyResponded = errors.New("already responded")

// CreateRsvp stores a guest's answer.
func CreateRsvp(ctx context.Context, db *sql.DB, eventID int64, name, email, response string, now time.Time) (*Rsvp, error) {
	r := Rsvp{EventID: eventID, Name: name, Email: NormaliseEmail(email), Response: response, CreatedAt: now, UpdatedAt: now}
	err := db.QueryRowContext(ctx, `INSERT INTO rsvps (event_id, name, email, response, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5) ON CONFLICT (event_id, email) DO NOTHING RETURNING id`,
		eventID, r.Name, r.Email, response, now).Scan(&r.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAlreadyResponded
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}
