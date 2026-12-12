// Package routes is the app's route list.
package routes

import (
	"net/http"

	"app/handlers/bookmarks"
	"app/support"
)

func Web(r *support.Router) {
	r.Handle("GET /up", func(w http.ResponseWriter, _ *http.Request) error {
		support.JSON(w, http.StatusOK, map[string]string{"status": "up"})
		return nil
	})
}

func API(r *support.Router, auth func(support.Handler) support.Handler, c *bookmarks.Controller) {
	r.Handle("GET /api/bookmarks", auth(c.Index))           // BookmarkController.index
	r.Handle("POST /api/bookmarks", auth(c.Store))          // BookmarkController.store
	r.Handle("DELETE /api/bookmarks/{id}", auth(c.Destroy)) // BookmarkController.destroy
}
