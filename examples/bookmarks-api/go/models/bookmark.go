package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"app/support"
)

type Bookmark struct {
	ID        int64
	UserID    int64
	URL       string
	Title     *string
	Tags      []string
	CreatedAt time.Time
}

// BookmarkResource is the JSON shape, fields in this order.
type BookmarkResource struct {
	ID        int64    `json:"id"`
	URL       string   `json:"url"`
	Title     *string  `json:"title"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"created_at"`
}

func (b Bookmark) Resource() BookmarkResource {
	return BookmarkResource{b.ID, b.URL, b.Title, b.Tags, b.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z")}
}

const bookmarkColumns = "id, user_id, url, title, tags, created_at"

func scanBookmark(row pgx.Row) (Bookmark, error) {
	var b Bookmark
	var tags []byte
	if err := row.Scan(&b.ID, &b.UserID, &b.URL, &b.Title, &tags, &b.CreatedAt); err != nil {
		return b, err
	}
	if err := json.Unmarshal(tags, &b.Tags); err != nil || b.Tags == nil {
		return b, fmt.Errorf("bookmark %d: tags are not a list of strings", b.ID)
	}
	return b, nil
}

// BookmarksForUser lists a user's bookmarks, newest first, optionally only those with tag.
func BookmarksForUser(ctx context.Context, db *support.Database, userID int64, tag *string) ([]Bookmark, error) {
	rows, err := db.Query(ctx, `SELECT `+bookmarkColumns+` FROM bookmarks
		WHERE user_id = $1 AND ($2::text IS NULL OR tags @> jsonb_build_array($2::text))
		ORDER BY created_at DESC, id DESC`, userID, tag)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bookmark{}
	for rows.Next() {
		b, err := scanBookmark(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func CreateBookmark(ctx context.Context, db *support.Database, userID int64, url string, title *string, tags []string) (Bookmark, error) {
	tagsJSON, err := json.Marshal(tags)
	if err != nil {
		return Bookmark{}, err
	}
	t := now()
	return scanBookmark(db.QueryRow(ctx, `INSERT INTO bookmarks (user_id, url, title, tags, created_at, updated_at)
		VALUES ($1, $2, $3, $4::jsonb, $5, $5) RETURNING `+bookmarkColumns, userID, url, title, string(tagsJSON), t))
}

func FindBookmark(ctx context.Context, db *support.Database, id int64) (*Bookmark, error) {
	b, err := scanBookmark(db.QueryRow(ctx, "SELECT "+bookmarkColumns+" FROM bookmarks WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func DeleteBookmark(ctx context.Context, db *support.Database, id int64) error {
	_, err := db.Exec(ctx, "DELETE FROM bookmarks WHERE id = $1", id)
	return err
}
