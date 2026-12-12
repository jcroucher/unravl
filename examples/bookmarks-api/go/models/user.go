// Package models holds one file per table: the row type and the queries the app runs.
package models

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"app/support"
)

type User struct {
	ID        int64
	Name      string
	Email     string
	CreatedAt time.Time
}

// NormaliseEmail: emails are stored and looked up trimmed and lowercased.
func NormaliseEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func CreateUser(ctx context.Context, db *support.Database, email, name string) (User, error) {
	u := User{Name: name, Email: NormaliseEmail(email), CreatedAt: now()}
	err := db.QueryRow(ctx, `INSERT INTO users (name, email, created_at, updated_at)
		VALUES ($1, $2, $3, $3) RETURNING id`, u.Name, u.Email, u.CreatedAt).Scan(&u.ID)
	return u, err
}

func findUser(ctx context.Context, db *support.Database, where string, arg any) (*User, error) {
	var u User
	err := db.QueryRow(ctx, "SELECT id, name, email, created_at FROM users WHERE "+where, arg).
		Scan(&u.ID, &u.Name, &u.Email, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func FindUser(ctx context.Context, db *support.Database, id int64) (*User, error) {
	return findUser(ctx, db, "id = $1", id)
}

func FindUserByEmail(ctx context.Context, db *support.Database, email string) (*User, error) {
	return findUser(ctx, db, "email = $1", NormaliseEmail(email))
}

// now is the current time in UTC, to the second (columns are TIMESTAMP(0)).
func now() time.Time { return time.Now().UTC().Truncate(time.Second) }
