// Package bootstrap wires config, database, router and middleware into one App.
package bootstrap

import (
	"io"
	"log"
	"net/http"

	"app/config"
	"app/database/migrations"
	"app/handlers/bookmarks"
	"app/middleware"
	"app/routes"
	"app/support"
)

type App struct {
	Config   config.Config
	DB       *support.Database
	Router   *support.Router
	Log      *log.Logger
	Migrator *support.Migrator
}

func New(cfg config.Config, logger *log.Logger) *App {
	db := &support.Database{
		URL:              cfg.DatabaseURL,
		Cloud:            cfg.Cloud,
		ConnectTimeout:   cfg.ConnectTimeout,
		StatementTimeout: cfg.StatementTimeout,
		MaxConnections:   cfg.MaxConnections,
	}
	router := support.NewRouter(support.Errors{Log: logger, Debug: cfg.Debug})
	routes.Web(router)
	routes.API(router, middleware.Auth(db), &bookmarks.Controller{DB: db})
	return &App{
		Config:   cfg,
		DB:       db,
		Router:   router,
		Log:      logger,
		Migrator: &support.Migrator{DB: db, Files: migrations.Files, Out: io.Discard},
	}
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.Router.ServeHTTP(w, r) }
