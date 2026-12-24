// Package locales holds every text a person reads, one file per language. JSON,
// because Go reads it without another module.
package locales

import "embed"

//go:embed *.json
var Files embed.FS
