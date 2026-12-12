// Package resources embeds the views so the binary carries its own templates.
package resources

import "embed"

//go:embed views
var Views embed.FS
