// Package bootstrap is the one place the app is wired: config, database, mailer, views, routes
// and middleware. Tests build the app the same way and call it in-process.
package bootstrap

import (
	"io"
	"io/fs"
	"log"
	"net/http"
	"time"

	"app/config"
	"app/database"
	"app/handlers"
	"app/handlers/auth"
	"app/handlers/events"
	"app/handlers/home"
	"app/handlers/rsvps"
	"app/mail"
	"app/middleware"
	"app/resources"
	"app/routes"
	"app/support"
)

type App struct {
	Config config.Config
	DB     *support.DB
	Mailer *mail.Mailer
	Log    *log.Logger
	Now    func() time.Time // the clock; tests may replace it
	router http.Handler
}

// New builds the app. Log output goes to logOut (stderr in production).
func New(cfg config.Config, logOut io.Writer) (*App, error) {
	a := &App{Config: cfg, DB: support.NewDB(cfg), Log: log.New(logOut, "", log.LstdFlags), Now: time.Now}
	now := func() time.Time { return a.Now().UTC() }
	var err error
	if a.Mailer, err = mail.New(cfg.MailDSN, cfg.MailFrom, cfg.Production(), a.Log, now); err != nil {
		return nil, err
	}
	viewFiles, _ := fs.Sub(resources.Views, "views")
	views, err := support.LoadViews(viewFiles)
	if err != nil {
		return nil, err
	}
	kernel := &support.Kernel{Debug: cfg.Debug, Log: a.Log}
	limiter := &support.Limiter{DB: a.DB, Now: now}
	mw := &middleware.Deps{DB: a.DB, Kernel: kernel, Limiter: limiter, Now: now,
		SecureCookie: !cfg.Local(), LaravelCloud: cfg.LaravelCloud}
	base := &handlers.Base{DB: a.DB, Views: views, Now: now}
	bcryptCost := cfg.BcryptRounds

	mux := http.NewServeMux()
	routes.Web(mux, kernel, mw, routes.Controllers{
		Home:     &home.Controller{Base: base},
		Register: &auth.RegisterController{Base: base, BcryptCost: bcryptCost},
		Session:  &auth.SessionController{Base: base, Limiter: limiter, ClientIP: mw.ClientIP},
		Events:   &events.Controller{Base: base, AppURL: cfg.URL},
		Rsvps:    &rsvps.Controller{Base: base, Mailer: a.Mailer, AppURL: cfg.URL, Log: a.Log},
	})
	a.router = &support.Router{Mux: mux, Kernel: kernel}
	return a, nil
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.router.ServeHTTP(w, r) }

// Migrator runs the embedded migrations against the app's database.
func (a *App) Migrator(out io.Writer) (*support.Migrator, error) {
	db, err := a.DB.Get()
	if err != nil {
		return nil, err
	}
	files, _ := fs.Sub(database.Migrations, "migrations")
	return &support.Migrator{DB: db, Files: files, Out: out}, nil
}
