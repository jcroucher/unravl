// Package bookmarks is BookmarkController: index, store, destroy.
package bookmarks

import (
	"net/http"
	"strconv"

	"app/middleware"
	"app/models"
	"app/support"
)

type Controller struct {
	DB *support.Database
}

func list(bs []models.Bookmark) []models.BookmarkResource {
	out := make([]models.BookmarkResource, len(bs))
	for i, b := range bs {
		out[i] = b.Resource()
	}
	return out
}

// Index: GET /api/bookmarks[?tag=...], newest first.
func (c *Controller) Index(w http.ResponseWriter, r *http.Request) error {
	q, err := support.Query(r)
	if err != nil {
		return err
	}
	v := &support.ValidationError{}
	tag := v.String("tag", q["tag"], false, nil, "", maxTagLength)
	if v.Failed() {
		return v
	}
	bs, err := models.BookmarksForUser(r.Context(), c.DB, middleware.User(r).ID, tag)
	if err != nil {
		return err
	}
	support.JSON(w, http.StatusOK, map[string]any{"data": list(bs)})
	return nil
}

// Store: POST /api/bookmarks.
func (c *Controller) Store(w http.ResponseWriter, r *http.Request) error {
	in, err := support.Input(r)
	if err != nil {
		return err
	}
	req, v := validateStore(in)
	if v.Failed() {
		return v
	}
	b, err := models.CreateBookmark(r.Context(), c.DB, middleware.User(r).ID, req.URL, req.Title, req.Tags)
	if err != nil {
		return err
	}
	support.JSON(w, http.StatusCreated, map[string]any{"data": b.Resource()})
	return nil
}

// Destroy: DELETE /api/bookmarks/{id}. Someone else's bookmark is a 404.
func (c *Controller) Destroy(w http.ResponseWriter, r *http.Request) error {
	if _, err := support.Input(r); err != nil {
		return err
	}
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		return support.Abort(http.StatusNotFound)
	}
	b, err := models.FindBookmark(r.Context(), c.DB, id)
	if err != nil {
		return err
	}
	if b == nil || b.UserID != middleware.User(r).ID {
		return support.Abort(http.StatusNotFound)
	}
	if err := models.DeleteBookmark(r.Context(), c.DB, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// parseID accepts ASCII digits only that fit a signed 64-bit integer.
func parseID(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil
}
