// Package report contains the offline dashboard assets.
package report

import _ "embed"

//go:embed report.html
var HTML string

// Cascadia Code, Latin subset from Fontsource 5.3.1. See OFL.txt.
//
//go:embed report.woff2
var Font []byte
