package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrEmailTaken = errors.New("email already taken")
)

type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

func NewStore(db *sql.DB) *Store { return &Store{DB: db, Now: time.Now} }

type User struct {
	ID    int64
	Email string
	Name  string
}

type Bookmark struct {
	ID        int64    `json:"id"`
	URL       string   `json:"url"`
	Title     *string  `json:"title"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"created_at"`
}

func (s *Store) CreateUser(ctx context.Context, email, name string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	res, err := s.DB.ExecContext(ctx,
		`INSERT INTO users (email, name, created_at) VALUES (?, ?, ?)`,
		email, name, formatTime(s.Now()))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	id, _ := res.LastInsertId()
	return User{ID: id, Email: email, Name: name}, nil
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	var u User
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, email, name FROM users WHERE email = ?`,
		strings.ToLower(strings.TrimSpace(email))).Scan(&u.ID, &u.Email, &u.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateToken issues a new random token for the user. Only its SHA-256 hash
// is stored, so the plain token is shown once and cannot be recovered.
func (s *Store) CreateToken(ctx context.Context, userID int64) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO api_tokens (user_id, token_hash, created_at) VALUES (?, ?, ?)`,
		userID, hashToken(token), formatTime(s.Now()))
	if err != nil {
		return "", err
	}
	return token, nil
}

// UserIDForToken returns the owner of a token, or ErrNotFound.
func (s *Store) UserIDForToken(ctx context.Context, token string) (int64, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT user_id FROM api_tokens WHERE token_hash = ?`, hashToken(token)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

func (s *Store) CreateBookmark(ctx context.Context, userID int64, url string, title *string, tags []string) (Bookmark, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Bookmark{}, err
	}
	defer tx.Rollback()

	created := formatTime(s.Now())
	res, err := tx.ExecContext(ctx,
		`INSERT INTO bookmarks (user_id, url, title, created_at) VALUES (?, ?, ?, ?)`,
		userID, url, title, created)
	if err != nil {
		return Bookmark{}, err
	}
	id, _ := res.LastInsertId()
	for i, tag := range tags {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO bookmark_tags (bookmark_id, tag, position) VALUES (?, ?, ?)`,
			id, tag, i); err != nil {
			return Bookmark{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Bookmark{}, err
	}
	if tags == nil {
		tags = []string{}
	}
	return Bookmark{ID: id, URL: url, Title: title, Tags: tags, CreatedAt: created}, nil
}

// ListBookmarks returns the user's bookmarks, newest first, optionally only
// those carrying tag.
func (s *Store) ListBookmarks(ctx context.Context, userID int64, tag string) ([]Bookmark, error) {
	q := `SELECT b.id, b.url, b.title, b.created_at FROM bookmarks b WHERE b.user_id = ?`
	args := []any{userID}
	if tag != "" {
		q += ` AND EXISTS (SELECT 1 FROM bookmark_tags t WHERE t.bookmark_id = b.id AND t.tag = ?)`
		args = append(args, tag)
	}
	q += ` ORDER BY b.created_at DESC, b.id DESC`

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	list := []Bookmark{}
	index := map[int64]int{}
	for rows.Next() {
		var b Bookmark
		var title sql.NullString
		if err := rows.Scan(&b.ID, &b.URL, &title, &b.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		if title.Valid {
			b.Title = &title.String
		}
		b.Tags = []string{}
		index[b.ID] = len(list)
		list = append(list, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return list, nil
	}

	// One query for all tags of this user's bookmarks (avoids N+1).
	trows, err := s.DB.QueryContext(ctx,
		`SELECT t.bookmark_id, t.tag FROM bookmark_tags t
		 JOIN bookmarks b ON b.id = t.bookmark_id
		 WHERE b.user_id = ? ORDER BY t.bookmark_id, t.position`, userID)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	for trows.Next() {
		var id int64
		var t string
		if err := trows.Scan(&id, &t); err != nil {
			return nil, err
		}
		if i, ok := index[id]; ok {
			list[i].Tags = append(list[i].Tags, t)
		}
	}
	return list, trows.Err()
}

// DeleteBookmark deletes a bookmark only if it belongs to userID. Someone
// else's bookmark is reported as ErrNotFound, same as a missing one.
func (s *Store) DeleteBookmark(ctx context.Context, userID, id int64) error {
	res, err := s.DB.ExecContext(ctx,
		`DELETE FROM bookmarks WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
