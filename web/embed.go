// Package web embeds the built user interface (web/dist, produced by `npm run build`).
package web

import "embed"

// Dist is the built UI. It holds only .gitkeep until the UI is built.
//
//go:embed all:dist
var Dist embed.FS
