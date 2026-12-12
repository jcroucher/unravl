package support

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Limiter counts hits per key per window in the cache table, so every instance sees the same
// counts (Laravel's RateLimiter on the database cache store).
type Limiter struct {
	DB  *DB
	Now func() time.Time
}

func (l *Limiter) now() time.Time { return l.Now().UTC().Truncate(time.Second) }

// Hit counts one attempt and returns the count in the current window and when it resets.
func (l *Limiter) Hit(ctx context.Context, key string, window time.Duration) (int, time.Time, error) {
	db, err := l.DB.Get()
	if err != nil {
		return 0, time.Time{}, err
	}
	now := l.now()
	var n int
	var reset time.Time
	err = db.QueryRowContext(ctx, `INSERT INTO cache (key, value, expires_at) VALUES ($1, '1', $2)
		ON CONFLICT (key) DO UPDATE SET
			value = CASE WHEN cache.expires_at <= $3 THEN '1'::jsonb ELSE to_jsonb((cache.value #>> '{}')::int + 1) END,
			expires_at = CASE WHEN cache.expires_at <= $3 THEN EXCLUDED.expires_at ELSE cache.expires_at END
		RETURNING (value #>> '{}')::int, expires_at`, key, now.Add(window), now).Scan(&n, &reset)
	return n, reset, err
}

// Attempts is the count in the current window (0 when none) and when it resets.
func (l *Limiter) Attempts(ctx context.Context, key string) (int, time.Time, error) {
	db, err := l.DB.Get()
	if err != nil {
		return 0, time.Time{}, err
	}
	var n int
	var reset time.Time
	err = db.QueryRowContext(ctx, `SELECT (value #>> '{}')::int, expires_at FROM cache WHERE key = $1 AND expires_at > $2`,
		key, l.now()).Scan(&n, &reset)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, time.Time{}, nil
	}
	return n, reset, err
}

// Clear forgets a key's attempts.
func (l *Limiter) Clear(ctx context.Context, key string) error {
	db, err := l.DB.Get()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DELETE FROM cache WHERE key = $1", key)
	return err
}

// SecondsUntil is the whole seconds from now until t, at least 1.
func (l *Limiter) SecondsUntil(t time.Time) int {
	s := int(t.Sub(l.now()).Seconds())
	if s < 1 {
		s = 1
	}
	return s
}
