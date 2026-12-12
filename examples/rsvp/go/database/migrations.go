// Package database embeds the migrations so the deployed binary carries its own schema.
package database

import "embed"

//go:embed migrations/*.sql
var Migrations embed.FS
