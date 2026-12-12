// Package middleware wraps handlers: body size and input, sessions, CSRF, auth, throttling.
// Routes use them in the order http.md sets: route match, 413, CSRF (403), auth, input (400).
package middleware

import (
	"context"
	"crypto/subtle"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"app/models"
	"app/support"
)

type Middleware func(http.Handler) http.Handler

// Deps are what the middleware need, given by bootstrap.
type Deps struct {
	DB           *support.DB
	Kernel       *support.Kernel
	Limiter      *support.Limiter
	Now          func() time.Time
	SecureCookie bool
	LaravelCloud bool // trust X-Forwarded-For for the client IP
}

const SessionCookie = "rsvp_session"

// requestTimeout bounds every request that touches the database, so none hangs.
const requestTimeout = 25 * time.Second

type userKey struct{}

// UserFrom returns the logged-in user, or nil.
func UserFrom(r *http.Request) *models.User {
	u, _ := r.Context().Value(userKey{}).(*models.User)
	return u
}

// Body refuses bodies over 2 MiB (413) and parses form or JSON input. Malformed input is only
// flagged here: it becomes a 400 after auth (Input).
func (d *Deps) Body(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		in := &support.Input{Values: map[string]any{}}
		if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.ContentLength > support.MaxBody {
				support.ErrorPage(w, r, http.StatusRequestEntityTooLarge, "The POST data is too large.")
				return
			}
			b, err := io.ReadAll(io.LimitReader(r.Body, support.MaxBody+1))
			if err != nil {
				support.ErrorPage(w, r, http.StatusBadRequest, "Bad Request")
				return
			}
			if len(b) > support.MaxBody {
				support.ErrorPage(w, r, http.StatusRequestEntityTooLarge, "The POST data is too large.")
				return
			}
			in = support.ParseBody(r.Header.Get("Content-Type"), b)
		}
		next.ServeHTTP(w, r.WithContext(support.WithInput(r.Context(), in)))
	})
}

// Session loads the session (or starts one) and saves it, with its cookie, before the response
// is written. If saving fails the request fails with a 500, never as if it had worked.
func (d *Deps) Session(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		r = r.WithContext(ctx)
		db, err := d.DB.Get()
		if err != nil {
			d.Kernel.Fail(w, r, err)
			return
		}
		id := ""
		if c, err := r.Cookie(SessionCookie); err == nil {
			id = c.Value
		}
		s, err := support.LoadSession(ctx, db, id, d.Now())
		if err != nil {
			d.Kernel.Fail(w, r, err)
			return
		}
		sw := &sessionWriter{ResponseWriter: w, save: func() error {
			if err := s.Save(ctx, db, d.Now()); err != nil {
				return err
			}
			http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: s.ID, Path: "/", MaxAge: int(support.SessionLifetime.Seconds()),
				HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: d.SecureCookie})
			return nil
		}, fail: func(err error) { d.Kernel.Fail(w, r, err) }}
		next.ServeHTTP(sw, r.WithContext(support.WithSession(ctx, s)))
		sw.WriteHeader(http.StatusOK) // a handler that wrote nothing still saves
	})
}

// sessionWriter saves the session when the handler first writes its headers.
type sessionWriter struct {
	http.ResponseWriter
	save   func() error
	fail   func(error)
	done   bool
	failed bool
}

func (w *sessionWriter) WriteHeader(code int) {
	if w.done {
		return
	}
	w.done = true
	if err := w.save(); err != nil {
		w.failed = true
		w.Header().Del("Location")
		w.fail(err)
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *sessionWriter) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	if w.failed {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

// CSRF checks the session's token on state-changing requests: the _token field or the
// X-CSRF-TOKEN header, compared in constant time. A mismatch is a 403 with X-CSRF-Error.
func (d *Deps) CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			token, _, _ := support.InputFrom(r.Context()).String("_token")
			if token == "" {
				token = r.Header.Get("X-CSRF-TOKEN")
			}
			want := support.SessionFrom(r).Token()
			if subtle.ConstantTimeCompare([]byte(token), []byte(want)) != 1 {
				w.Header().Set("X-CSRF-Error", "token-mismatch")
				msg := "CSRF token mismatch."
				if !support.WantsJSON(r) {
					msg = "Page Expired: this page was open too long or your session ended. Go back, reload the page and try again."
				}
				support.ErrorPage(w, r, http.StatusForbidden, msg)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// LoadUser puts the session's user (if any) in the request, for auth and for the layout.
func (d *Deps) LoadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := support.SessionFrom(r).UserID(); id != 0 {
			db, err := d.DB.Get()
			if err != nil {
				d.Kernel.Fail(w, r, err)
				return
			}
			u, err := models.FindUser(r.Context(), db, id)
			if err != nil {
				d.Kernel.Fail(w, r, err)
				return
			}
			if u != nil {
				r = r.WithContext(context.WithValue(r.Context(), userKey{}, u))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Auth lets logged-in users through; others go to /login (HTML) or get a 401 (JSON).
func (d *Deps) Auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserFrom(r) == nil {
			if support.WantsJSON(r) {
				support.ErrorPage(w, r, http.StatusUnauthorized, "Unauthenticated.")
				return
			}
			if r.Method == http.MethodGet {
				support.SessionFrom(r).SetIntended(r.URL.RequestURI())
			}
			support.Redirect(w, r, "/login")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Guest sends logged-in users home from the login and register pages.
func (d *Deps) Guest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserFrom(r) != nil {
			support.Redirect(w, r, "/events")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Input answers 400 for malformed input (bad percent-encoding, invalid UTF-8, NUL) in the path,
// query or body, and for a JSON body that isn't valid JSON.
func (d *Deps) Input(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		in := support.InputFrom(r.Context())
		if in.BadJSON {
			support.ErrorPage(w, r, http.StatusBadRequest, "The request body is not valid JSON.")
			return
		}
		if in.Malformed || !support.CleanPath(r.URL.Path) || support.ParseQuery(r.URL.RawQuery).Malformed {
			support.ErrorPage(w, r, http.StatusBadRequest, "Bad Request")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Throttle allows max requests per window per client IP for one route, like Laravel's throttle
// middleware: over the limit, 429 with Retry-After.
func (d *Deps) Throttle(name string, max int, window time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n, reset, err := d.Limiter.Hit(r.Context(), "throttle:"+name+"|"+d.ClientIP(r), window)
			if err != nil {
				d.Kernel.Fail(w, r, err)
				return
			}
			if n > max {
				w.Header().Set("Retry-After", strconv.Itoa(d.Limiter.SecondsUntil(reset)))
				msg := "Too Many Attempts."
				if !support.WantsJSON(r) {
					msg = "Too many requests. Please wait a minute and try again."
				}
				support.ErrorPage(w, r, http.StatusTooManyRequests, msg)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP is the socket's address, or on Laravel Cloud the last X-Forwarded-For entry (the
// one Cloud's proxy added).
func (d *Deps) ClientIP(r *http.Request) string {
	if d.LaravelCloud {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			parts := strings.Split(xff[len(xff)-1], ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Chain applies middleware so the first listed runs first.
func Chain(h http.Handler, mw ...Middleware) http.Handler {
	for i := len(mw) - 1; i >= 0; i-- {
		h = mw[i](h)
	}
	return h
}
