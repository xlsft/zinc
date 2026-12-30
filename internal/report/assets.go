// Package report renders the self-contained HTML dashboard.
package report

import _ "embed"

//go:embed report.html
var dashboard string

// Cascadia Code, Latin subset from Fontsource 5.3.1. See OFL.txt.
//
//go:embed report.woff2
var font []byte
