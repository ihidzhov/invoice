// Package web embeds the interface into the executable.
package web

import "embed"

//go:embed templates static
var Files embed.FS
