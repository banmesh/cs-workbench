// Package web embeds the templates and static files.
package web

import "embed"

//go:embed templates static
var FS embed.FS
