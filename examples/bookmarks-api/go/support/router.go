package support

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Router wraps ServeMux: route match first (JSON/HTML 404 and 405, OPTIONS, Allow), then the
// body cap, then the route's own middleware and action.
type Router struct {
	mux    *http.ServeMux
	Errors Errors
}

func NewRouter(errs Errors) *Router { return &Router{mux: http.NewServeMux(), Errors: errs} }

// Handle registers "METHOD /path" (GET routes also answer HEAD).
func (rt *Router) Handle(pattern string, h Handler) { rt.mux.Handle(pattern, rt.Errors.Wrap(h)) }

var probeMethods = []string{"DELETE", "GET", "PATCH", "POST", "PUT"}

const requestTimeout = 25 * time.Second

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	defer func() {
		if v := recover(); v != nil {
			if v == http.ErrAbortHandler {
				panic(v)
			}
			rt.Errors.Render(w, r, fmt.Errorf("panic: %v", v))
		}
	}()

	if !normalisePath(r) {
		Error(w, r, http.StatusNotFound, "Not Found")
		return
	}
	allow := rt.allowed(r)
	switch {
	case slices.Contains(allow, r.Method):
		r, err := ReadBody(r)
		if err != nil {
			rt.Errors.Render(w, r, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		rt.mux.ServeHTTP(w, r.WithContext(ctx))
	case len(allow) == 0:
		Error(w, r, http.StatusNotFound, "Not Found")
	case r.Method == http.MethodOptions:
		w.Header().Set("Allow", strings.Join(allow, ", "))
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusOK)
	default:
		w.Header().Set("Allow", strings.Join(allow, ", "))
		Error(w, r, http.StatusMethodNotAllowed, "Method Not Allowed")
	}
}

// allowed lists the methods registered for the request's path, alphabetically, with HEAD
// wherever there is GET.
func (rt *Router) allowed(r *http.Request) []string {
	var out []string
	probe := r.Clone(r.Context())
	for _, m := range probeMethods {
		probe.Method = m
		if _, pattern := rt.mux.Handler(probe); pattern != "" {
			out = append(out, m)
			if m == http.MethodGet {
				out = append(out, http.MethodHead)
			}
		}
	}
	return out
}

// normalisePath ignores trailing slashes and refuses paths ServeMux would redirect (doubled
// slashes, dot segments): paths are matched as sent.
func normalisePath(r *http.Request) bool {
	if r.URL.Path == "" || r.URL.Path[0] != '/' {
		return false
	}
	trim := func(p string) string {
		if t := strings.TrimRight(p, "/"); t != "" {
			return t
		}
		return "/"
	}
	r.URL.Path = trim(r.URL.Path)
	if r.URL.RawPath != "" {
		r.URL.RawPath = trim(r.URL.RawPath)
	}
	if strings.Contains(r.URL.Path, "//") || strings.Contains(r.URL.EscapedPath(), "//") {
		return false
	}
	for _, seg := range strings.Split(r.URL.Path, "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
