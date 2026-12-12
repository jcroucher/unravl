// Package handlers holds what every controller shares; each resource has its own package.
package handlers

import (
	"net/http"
	"regexp"
	"strconv"
	"time"

	"app/middleware"
	"app/support"
)

// Base is given to every controller by bootstrap: the database, the views and the clock.
type Base struct {
	DB    *support.DB
	Views *support.Views
	Now   func() time.Time
}

// Render shows a page with the shared values (user, CSRF token, flashed errors, old input,
// status) under .S and the page's own data under .P.
func (b *Base) Render(w http.ResponseWriter, r *http.Request, name string, page any) error {
	sh := support.SessionFrom(r).Shared()
	if u := middleware.UserFrom(r); u != nil {
		sh.User = &support.SharedUser{Name: u.Name, Email: u.Email}
	}
	return b.Views.Render(w, http.StatusOK, name, sh, page)
}

var digits = regexp.MustCompile(`^[0-9]+$`)

// ID parses an {id} path parameter: ASCII digits only, within int64; anything else is a 404.
func ID(r *http.Request, name string) (int64, error) {
	s := r.PathValue(name)
	if !digits.MatchString(s) {
		return 0, support.Abort(http.StatusNotFound)
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, support.Abort(http.StatusNotFound)
	}
	return id, nil
}
