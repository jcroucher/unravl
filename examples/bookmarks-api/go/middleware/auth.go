// Package middleware wraps actions: here, API token authentication.
package middleware

import (
	"context"
	"crypto/subtle"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"app/models"
	"app/support"
)

type userKey struct{}

var tokenShape = regexp.MustCompile(`^([0-9]+)\|([0-9a-f]{64})$`)

var unauthenticated = support.Abort(http.StatusUnauthorized, "Unauthenticated.")

// Auth resolves the bearer token's user or answers 401.
func Auth(db *support.Database) func(support.Handler) support.Handler {
	return func(next support.Handler) support.Handler {
		return func(w http.ResponseWriter, r *http.Request) error {
			id, secret, ok := bearerToken(r)
			if !ok {
				return unauthenticated
			}
			tok, err := models.FindToken(r.Context(), db, id)
			if err != nil {
				return err
			}
			if tok == nil || subtle.ConstantTimeCompare([]byte(models.HashToken(secret)), []byte(tok.Hash)) != 1 {
				return unauthenticated
			}
			user, err := models.FindUser(r.Context(), db, tok.UserID)
			if err != nil {
				return err
			}
			if user == nil {
				return unauthenticated
			}
			if err := models.TouchToken(r.Context(), db, tok.ID); err != nil {
				return err
			}
			return next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
		}
	}
}

// User is the authenticated user (set by Auth).
func User(r *http.Request) *models.User { return r.Context().Value(userKey{}).(*models.User) }

// bearerToken reads "Bearer <id>|<secret>" (scheme in any case, one or more spaces) and checks
// the token's shape before anything touches the database.
func bearerToken(r *http.Request) (int64, string, bool) {
	scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return 0, "", false
	}
	token = strings.TrimSpace(token)
	m := tokenShape.FindStringSubmatch(token)
	if m == nil {
		return 0, "", false
	}
	id, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, "", false
	}
	return id, m[2], true
}
