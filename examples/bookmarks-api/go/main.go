// The app binary: no arguments (or "serve") serves; anything else is a console command.
package main

import (
	"log"
	"os"

	"app/bootstrap"
	"app/commands"
	"app/config"
)

func main() {
	config.LoadDotEnv(".env")
	cfg := config.Load(os.Getenv)
	logger := log.New(os.Stderr, "", log.LstdFlags)
	app := bootstrap.New(cfg, logger)
	os.Exit(commands.Run(app, os.Args[1:], os.Stdout, os.Stderr))
}
