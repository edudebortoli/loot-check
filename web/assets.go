package web

import (
	"embed"
	"io/fs"
)

//go:embed all:index.html
var content embed.FS

// FS exposes the embedded UI assets (spec FR-9, ADR-1).
func FS() fs.FS { return content }
