package validation

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	providerRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	profileRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]{0,199}$`)
	commandRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)
)

func ValidProviderName(name string) bool {
	return providerRe.MatchString(name)
}

func ValidProfileName(name string) bool {
	if !profileRe.MatchString(name) {
		return false
	}
	return !strings.HasSuffix(name, " ")
}

func ValidCommandName(name string) bool {
	return commandRe.MatchString(name)
}

func ValidLabel(label string) bool {
	return strings.TrimSpace(label) != "" && utf8.RuneCountInString(label) <= 80 && plain(label)
}

func ValidPath(path string) bool {
	return path != "" && plain(path)
}

func plain(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, Deceptive)
}

// Deceptive reports whether r makes a terminal do something, or show the text
// around it in another order than it has.
func Deceptive(r rune) bool {
	switch {
	case unicode.IsControl(r), // also C1
		r == '\u061c', r == '\u200e', r == '\u200f',
		r >= '\u2028' && r <= '\u202e',
		r >= '\u2066' && r <= '\u2069':
		return true
	}
	return false
}

// Printable is s as it can be shown on a terminal. Files can be edited by hand
// and folders can have any name.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if Deceptive(r) {
			return '?'
		}
		return r
	}, strings.ToValidUTF8(s, "?"))
}
