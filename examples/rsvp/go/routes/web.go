// Package routes is the app's route list: verb + path → controller action, with middleware.
package routes

import (
	"net/http"
	"time"

	"app/handlers/auth"
	"app/handlers/events"
	"app/handlers/home"
	"app/handlers/rsvps"
	"app/middleware"
	"app/support"
)

type Controllers struct {
	Home     *home.Controller
	Register *auth.RegisterController
	Session  *auth.SessionController
	Events   *events.Controller
	Rsvps    *rsvps.Controller
}

// Web registers the routes. Every page goes through the web group (body cap, session, CSRF,
// current user); then auth or guest; then the input check (400).
//
//	GET  /up                  health (no session, no database)
//	GET  /                    Home.Show
//	GET  /register            Register.Create     [guest]
//	POST /register            Register.Store      [guest]
//	GET  /login               Session.Create      [guest]
//	POST /login               Session.Store       [guest]
//	POST /logout              Session.Destroy     [auth]
//	GET  /events              Events.Index        [auth]
//	GET  /events/create       Events.Create       [auth]
//	POST /events              Events.Store        [auth]
//	GET  /events/{id}         Events.Show         [auth]
//	GET  /e/{slug}            Rsvps.Create        (public)
//	POST /e/{slug}/rsvps      Rsvps.Store         (public, throttle 10/min per IP)
func Web(mux *http.ServeMux, k *support.Kernel, m *middleware.Deps, c Controllers) {
	web := func(h support.Handler, extra ...middleware.Middleware) http.Handler {
		mw := append([]middleware.Middleware{m.Body, m.Session, m.CSRF, m.LoadUser}, extra...)
		return middleware.Chain(k.Handle(h), append(mw, m.Input)...)
	}
	rsvpThrottle := m.Throttle("rsvps.store", 10, time.Minute)

	mux.HandleFunc("GET /up", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte("<!DOCTYPE html><title>Up</title><p>Application up.</p>\n"))
	})
	mux.Handle("GET /{$}", web(c.Home.Show))
	mux.Handle("GET /register", web(c.Register.Create, m.Guest))
	mux.Handle("POST /register", web(c.Register.Store, m.Guest))
	mux.Handle("GET /login", web(c.Session.Create, m.Guest))
	mux.Handle("POST /login", web(c.Session.Store, m.Guest))
	mux.Handle("POST /logout", web(c.Session.Destroy, m.Auth))
	mux.Handle("GET /events", web(c.Events.Index, m.Auth))
	mux.Handle("GET /events/create", web(c.Events.Create, m.Auth))
	mux.Handle("POST /events", web(c.Events.Store, m.Auth))
	mux.Handle("GET /events/{id}", web(c.Events.Show, m.Auth))
	mux.Handle("GET /e/{slug}", web(c.Rsvps.Create))
	mux.Handle("POST /e/{slug}/rsvps", web(c.Rsvps.Store, rsvpThrottle))
}
