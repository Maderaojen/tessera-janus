package providers

import "embed"

// BuiltinFS embeds the built-in declarative provider definitions.
//
//go:embed *.json
var BuiltinFS embed.FS
