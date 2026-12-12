// Package home is the welcome page.
package home

import (
	"net/http"

	"app/handlers"
)

type Controller struct{ *handlers.Base }

// Show is GET /.
func (c *Controller) Show(w http.ResponseWriter, r *http.Request) error {
	return c.Render(w, r, "welcome", nil)
}
