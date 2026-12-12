package models

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"

	"app/support"
)

// PersonalAccessToken is a Sanctum-shaped token: shown once as "<id>|<secret>", stored as
// the sha256 of the secret.
type PersonalAccessToken struct {
	ID     int64
	UserID int64
	Hash   string
}

func HashToken(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// CreateToken returns the plain-text token; only its hash is stored.
func CreateToken(ctx context.Context, db *support.Database, userID int64, name string) (string, error) {
	b := make([]byte, 32)
	rand.Read(b)
	secret := hex.EncodeToString(b)
	var id int64
	err := db.QueryRow(ctx, `INSERT INTO personal_access_tokens (user_id, name, token, created_at)
		VALUES ($1, $2, $3, $4) RETURNING id`, userID, name, HashToken(secret), now()).Scan(&id)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(id, 10) + "|" + secret, nil
}

func FindToken(ctx context.Context, db *support.Database, id int64) (*PersonalAccessToken, error) {
	var t PersonalAccessToken
	err := db.QueryRow(ctx, "SELECT id, user_id, token FROM personal_access_tokens WHERE id = $1", id).
		Scan(&t.ID, &t.UserID, &t.Hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func TouchToken(ctx context.Context, db *support.Database, id int64) error {
	_, err := db.Exec(ctx, "UPDATE personal_access_tokens SET last_used_at = $1 WHERE id = $2", now(), id)
	return err
}
