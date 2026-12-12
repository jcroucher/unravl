package support

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

// SessionLifetime is Laravel's default: a session expires after 120 minutes of inactivity.
const SessionLifetime = 120 * time.Minute

// Session is the request's server-side session (a row in the sessions table).
type Session struct {
	ID      string
	oldID   string // set by Regenerate: deleted when the session is saved
	data    payload
	current map[string]json.RawMessage // flashed by the previous request, readable now
}

type payload struct {
	Token    string                     `json:"_token,omitempty"`
	UserID   int64                      `json:"user_id,omitempty"`
	Intended string                     `json:"url_intended,omitempty"`
	Flash    map[string]json.RawMessage `json:"_flash,omitempty"` // for the next request only
}

type sessionKey struct{}

func WithSession(ctx context.Context, s *Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, s)
}

// SessionFrom returns the request's session, or nil outside the session middleware.
func SessionFrom(r interface{ Context() context.Context }) *Session {
	s, _ := r.Context().Value(sessionKey{}).(*Session)
	return s
}

var sessionID = regexp.MustCompile(`^[0-9a-f]{64}$`)

// RandomHex returns n secure random bytes as hex.
func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return hex.EncodeToString(b)
}

// LoadSession finds a live session by id, or starts a new one.
func LoadSession(ctx context.Context, db *sql.DB, id string, now time.Time) (*Session, error) {
	s := &Session{current: map[string]json.RawMessage{}}
	if sessionID.MatchString(id) {
		var raw []byte
		err := db.QueryRowContext(ctx, "SELECT payload FROM sessions WHERE id = $1 AND last_activity > $2",
			id, now.Add(-SessionLifetime)).Scan(&raw)
		switch {
		case err == nil:
			if err := json.Unmarshal(raw, &s.data); err != nil {
				return nil, err
			}
			s.ID = id
			s.current, s.data.Flash = s.data.Flash, nil
			if s.current == nil {
				s.current = map[string]json.RawMessage{}
			}
			return s, nil
		case !errors.Is(err, sql.ErrNoRows):
			return nil, err
		}
	}
	s.ID = RandomHex(32)
	return s, nil
}

// Save writes the session and removes the one it replaced. Old sessions are swept with a 2 in
// 100 chance, as in Laravel.
func (s *Session) Save(ctx context.Context, db *sql.DB, now time.Time) error {
	b, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	if s.oldID != "" {
		if _, err := db.ExecContext(ctx, "DELETE FROM sessions WHERE id = $1", s.oldID); err != nil {
			return err
		}
		s.oldID = ""
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO sessions (id, payload, last_activity) VALUES ($1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET payload = EXCLUDED.payload, last_activity = EXCLUDED.last_activity`,
		s.ID, b, now); err != nil {
		return err
	}
	if RandomHex(1) < "05" { // about 2 in 100 (5 of 256)
		_, err = db.ExecContext(ctx, "DELETE FROM sessions WHERE last_activity <= $1", now.Add(-SessionLifetime))
	}
	return err
}

// Token is the CSRF token, created on first use.
func (s *Session) Token() string {
	if s.data.Token == "" {
		s.data.Token = RandomHex(32)
	}
	return s.data.Token
}

func (s *Session) UserID() int64 { return s.data.UserID }

// Login regenerates the session id (and CSRF token) and stores the user.
func (s *Session) Login(userID int64) {
	s.Regenerate()
	s.data.UserID = userID
}

// Regenerate gives the session a new id and a new CSRF token, keeping its data.
func (s *Session) Regenerate() {
	if s.oldID == "" {
		s.oldID = s.ID
	}
	s.ID = RandomHex(32)
	s.data.Token = ""
}

// Invalidate empties the session and gives it a new id (logout).
func (s *Session) Invalidate() {
	s.Regenerate()
	s.data = payload{}
	s.current = map[string]json.RawMessage{}
}

// SetIntended remembers the page an unauthenticated visitor wanted; PullIntended takes it.
func (s *Session) SetIntended(url string) { s.data.Intended = url }

func (s *Session) PullIntended(def string) string {
	u := s.data.Intended
	s.data.Intended = ""
	if u == "" {
		return def
	}
	return u
}

// Flash stores a value for the next request only.
func (s *Session) Flash(key string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	if s.data.Flash == nil {
		s.data.Flash = map[string]json.RawMessage{}
	}
	s.data.Flash[key] = b
}

// Flashed reads a value flashed by the previous request into v; false if there is none.
func (s *Session) Flashed(key string, v any) bool {
	b, ok := s.current[key]
	return ok && json.Unmarshal(b, v) == nil
}

// Shared builds the values every view can read: the CSRF token and the flashed errors, old
// input and status. The caller adds the user.
func (s *Session) Shared() Shared {
	sh := Shared{CSRF: s.Token()}
	s.Flashed("errors", &sh.Errors)
	s.Flashed("old", &sh.Old)
	s.Flashed("status", &sh.Status)
	return sh
}
