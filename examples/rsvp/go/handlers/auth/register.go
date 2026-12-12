// Package auth registers organisers and logs them in and out.
package auth

import (
	"errors"
	"net/http"

	"golang.org/x/crypto/bcrypt"

	"app/handlers"
	"app/models"
	"app/support"
)

type RegisterController struct {
	*handlers.Base
	BcryptCost int
}

// Create is GET /register.
func (c *RegisterController) Create(w http.ResponseWriter, r *http.Request) error {
	return c.Render(w, r, "auth.register", nil)
}

// Store is POST /register: validate, store the hash, log in.
func (c *RegisterController) Store(w http.ResponseWriter, r *http.Request) error {
	v := support.Validate(support.InputFrom(r.Context()))
	name := v.Field("name").Required().Max(255).Value()
	email := v.Field("email").Required().Email().Max(255).Value()
	password := v.Field("password").Required().Confirmed().Min(8).MaxBytes(72).Value()
	db, err := c.DB.Get()
	if err != nil {
		return err
	}
	if email != "" && !hasError(v, "email") {
		u, err := models.FindUserByEmail(r.Context(), db, email)
		if err != nil {
			return err
		}
		if u != nil {
			v.Errors.Add("email", "The email has already been taken.")
		}
	}
	if v.Fails() {
		return &support.ValidationError{Errors: v.Errors, Back: "/register"}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), c.BcryptCost)
	if err != nil {
		return err
	}
	u, err := models.CreateUser(r.Context(), db, name, email, string(hash), c.Now().UTC())
	if errors.Is(err, models.ErrEmailTaken) { // registered between the check and the insert
		v.Errors.Add("email", "The email has already been taken.")
		return &support.ValidationError{Errors: v.Errors, Back: "/register"}
	}
	if err != nil {
		return err
	}
	support.SessionFrom(r).Login(u.ID)
	support.Redirect(w, r, "/events")
	return nil
}

func hasError(v *support.Validator, field string) bool { return len(v.Errors.Map()[field]) > 0 }
