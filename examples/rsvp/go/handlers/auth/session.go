package auth

import (
	"fmt"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"app/handlers"
	"app/models"
	"app/support"
)

// maxLoginAttempts failed logins per email and IP per minute, as Laravel Fortify's limiter.
const maxLoginAttempts = 5

type SessionController struct {
	*handlers.Base
	Limiter  *support.Limiter
	ClientIP func(*http.Request) string
}

// Create is GET /login.
func (c *SessionController) Create(w http.ResponseWriter, r *http.Request) error {
	return c.Render(w, r, "auth.login", nil)
}

// dummyHash is compared when the email is unknown, so both cases take about as long.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not a real password"), bcrypt.DefaultCost)

// Store is POST /login.
func (c *SessionController) Store(w http.ResponseWriter, r *http.Request) error {
	v := support.Validate(support.InputFrom(r.Context()))
	email := v.Field("email").Required().Email().Value()
	password := v.Field("password").Required().Value()
	if v.Fails() {
		return &support.ValidationError{Errors: v.Errors, Back: "/login"}
	}
	key := "login:" + models.NormaliseEmail(email) + "|" + c.ClientIP(r)
	n, reset, err := c.Limiter.Attempts(r.Context(), key)
	if err != nil {
		return err
	}
	if n >= maxLoginAttempts {
		v.Errors.Add("email", fmt.Sprintf("Too many login attempts. Please try again in %d seconds.", c.Limiter.SecondsUntil(reset)))
		return &support.ValidationError{Errors: v.Errors, Back: "/login"}
	}
	db, err := c.DB.Get()
	if err != nil {
		return err
	}
	u, err := models.FindUserByEmail(r.Context(), db, email)
	if err != nil {
		return err
	}
	hash := dummyHash
	if u != nil {
		hash = []byte(u.Password)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || u == nil {
		if _, _, err := c.Limiter.Hit(r.Context(), key, time.Minute); err != nil {
			return err
		}
		v.Errors.Add("email", "These credentials do not match our records.")
		return &support.ValidationError{Errors: v.Errors, Back: "/login"}
	}
	if err := c.Limiter.Clear(r.Context(), key); err != nil {
		return err
	}
	s := support.SessionFrom(r)
	s.Login(u.ID)
	support.Redirect(w, r, s.PullIntended("/events"))
	return nil
}

// Destroy is POST /logout: a fresh session (new id, new CSRF token), then home.
func (c *SessionController) Destroy(w http.ResponseWriter, r *http.Request) error {
	support.SessionFrom(r).Invalidate()
	support.Redirect(w, r, "/")
	return nil
}
