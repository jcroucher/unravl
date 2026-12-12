// The entry point: `./app` serves; `./app <command>` runs a console command.
package main

import (
	"os"

	"app/commands"
)

func main() { os.Exit(commands.Run(os.Args[1:], os.Stdout, os.Stderr)) }
