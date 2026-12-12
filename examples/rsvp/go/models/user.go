// Package models holds one file per table: the row type and the queries the app runs.
package models

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type User struct {
	ID        int64
	Name      string
	Email     string
	Password  string // bcrypt hash
	CreatedAt time.Time
	UpdatedAt time.Time
}

const userColumns = "id, name, email, password, created_at, updated_at"

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Password, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// NormaliseEmail is how emails are stored and looked up: trimmed and lowercased.
func NormaliseEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// FindUser returns the user with id, or nil.
func FindUser(ctx context.Context, db *sql.DB, id int64) (*User, error) {
	return scanUser(db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1", id))
}

// FindUserByEmail returns the user with that email (normalised), or nil.
func FindUserByEmail(ctx context.Context, db *sql.DB, email string) (*User, error) {
	return scanUser(db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE email = $1", NormaliseEmail(email)))
}

// ErrEmailTaken is returned by CreateUser when the email is already registered.
var ErrEmailTaken = errors.New("email taken")

// CreateUser stores a user; hash is the bcrypt hash, never the password.
func CreateUser(ctx context.Context, db *sql.DB, name, email, hash string, now time.Time) (*User, error) {
	u, err := scanUser(db.QueryRowContext(ctx, `INSERT INTO users (name, email, password, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $4) ON CONFLICT (email) DO NOTHING RETURNING `+userColumns,
		name, NormaliseEmail(email), hash, now))
	if err == nil && u == nil {
		return nil, ErrEmailTaken
	}
	return u, err
}
