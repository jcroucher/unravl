package support

import (
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"
)

// Router wraps ServeMux with Laravel's edges: trailing slashes ignored, 404 and 405 (with
// Allow) in the request's format, OPTIONS answered with Allow, the security headers on every
// response, and panics turned into a 500.
type Router struct {
	Mux    *http.ServeMux
	Kernel *Kernel
}

var methods = []string{"DELETE", "GET", "PATCH", "POST", "PUT"}

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	defer func() {
		if v := recover(); v != nil {
			if v == http.ErrAbortHandler {
				panic(v)
			}
			rt.Kernel.Fail(w, r, fmt.Errorf("panic: %v", v))
		}
	}()

	p := strings.TrimRight(r.URL.Path, "/")
	if p == "" {
		p = "/"
	}
	if p != path.Clean(p) || !strings.HasPrefix(p, "/") { // "//x" or "/a/../b": matched as sent, so unknown
		ErrorPage(w, r, http.StatusNotFound, "Not Found")
		return
	}
	r.URL.Path = p
	if r.URL.RawPath != "" {
		r.URL.RawPath = strings.TrimRight(r.URL.RawPath, "/")
	}

	if r.Method == http.MethodOptions {
		allow := rt.allowed(r)
		if len(allow) == 0 {
			ErrorPage(w, r, http.StatusNotFound, "Not Found")
			return
		}
		w.Header().Set("Allow", strings.Join(allow, ", "))
		w.WriteHeader(http.StatusOK)
		return
	}
	if _, pattern := rt.Mux.Handler(r); pattern != "" {
		rt.Mux.ServeHTTP(w, r) // ServeHTTP, not the returned handler, so r.PathValue works
		return
	}
	allow := rt.allowed(r)
	if len(allow) == 0 {
		ErrorPage(w, r, http.StatusNotFound, "Not Found")
		return
	}
	w.Header().Set("Allow", strings.Join(allow, ", "))
	ErrorPage(w, r, http.StatusMethodNotAllowed, "Method Not Allowed")
}

// allowed lists the methods the path answers, HEAD with GET, alphabetically.
func (rt *Router) allowed(r *http.Request) []string {
	var allow []string
	for _, m := range methods {
		probe := r.Clone(r.Context())
		probe.Method = m
		if _, pattern := rt.Mux.Handler(probe); pattern != "" {
			allow = append(allow, m)
			if m == "GET" {
				allow = append(allow, "HEAD")
			}
		}
	}
	slices.Sort(allow)
	return allow
}
