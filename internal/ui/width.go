package ui

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Maderaojen/tessera-janus/internal/validation"
)

var sequence = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b")

// onlyColors keeps the colors of the panel, and drops what else a name could make
// the terminal do.
func onlyColors(line string) string {
	var b strings.Builder
	last := 0
	text := func(s string) {
		b.WriteString(strings.Map(func(r rune) rune {
			if validation.Deceptive(r) {
				return -1
			}
			return r
		}, strings.ToValidUTF8(s, "?")))
	}
	for _, at := range sequence.FindAllStringIndex(line, -1) {
		text(line[last:at[0]])
		if line[at[1]-1] == 'm' {
			b.WriteString(line[at[0]:at[1]])
		}
		last = at[1]
	}
	text(line[last:])
	return b.String()
}

// StripANSI removes CSI escape sequences (e.g. \x1b[...m) from s.
func StripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !(s[j] >= '@' && s[j] <= '~') {
				j++
			}
			if j < len(s) {
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// RuneWidth returns the terminal cell width of a single rune.
func RuneWidth(r rune) int {
	if r == 0 || r < 0x20 || (r >= 0x7f && r < 0xa0) {
		return 0
	}
	// Combining diacritical marks
	if (r >= 0x0300 && r <= 0x036f) || (r >= 0x1ab0 && r <= 0x1aff) ||
		(r >= 0x1dc0 && r <= 0x1dff) || (r >= 0x20d0 && r <= 0x20ff) ||
		(r >= 0xfe20 && r <= 0xfe2f) {
		return 0
	}
	// East Asian Wide / Fullwidth blocks & common wide symbols
	if (r >= 0x1100 && r <= 0x115f) ||
		r == 0x2329 || r == 0x232a ||
		(r >= 0x2e80 && r <= 0x303e) ||
		(r >= 0x3040 && r <= 0x33ff) ||
		(r >= 0x3400 && r <= 0x4dbf) ||
		(r >= 0x4e00 && r <= 0xa4cf) ||
		(r >= 0xac00 && r <= 0xd7a3) ||
		(r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0xfe10 && r <= 0xfe19) ||
		(r >= 0xfe30 && r <= 0xfe6f) ||
		(r >= 0xff01 && r <= 0xff60) ||
		(r >= 0xffe0 && r <= 0xffe6) ||
		(r >= 0x1f300 && r <= 0x1faff) ||
		(r >= 0x20000 && r <= 0x3fffd) {
		return 2
	}
	return 1
}

// DisplayWidth returns the visible terminal column width of s, ignoring ANSI sequences.
func DisplayWidth(s string) int {
	plain := StripANSI(s)
	w := 0
	for len(plain) > 0 {
		r, size := utf8.DecodeRuneInString(plain)
		w += RuneWidth(r)
		plain = plain[size:]
	}
	return w
}

// Truncate shortens plain text s to at most maxW columns, appending "…" if truncated.
func Truncate(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if DisplayWidth(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		rw := RuneWidth(r)
		if w+rw > maxW-1 {
			break
		}
		b.WriteRune(r)
		w += rw
		s = s[size:]
	}
	b.WriteRune('…')
	return b.String()
}

// TruncatePath shortens a path keeping its tail when possible (e.g. "…/profiles/work").
func TruncatePath(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if DisplayWidth(s) <= maxW {
		return s
	}
	if maxW <= 3 {
		return Truncate(s, maxW)
	}
	runes := []rune(s)
	w := 1 // leading '…'
	start := len(runes)
	for i := len(runes) - 1; i >= 0; i-- {
		rw := RuneWidth(runes[i])
		if w+rw > maxW {
			break
		}
		w += rw
		start = i
	}
	return "…" + string(runes[start:])
}

// PadRight pads s with spaces on the right so its visible width reaches width.
func PadRight(s string, width int) string {
	dw := DisplayWidth(s)
	if dw >= width {
		return s
	}
	return s + strings.Repeat(" ", width-dw)
}

// wrap breaks plain text into lines of at most maxW columns, between words
// when it can.
func wrap(s string, maxW int) []string {
	var lines []string
	line, w := "", 0
	for _, r := range s {
		if w+RuneWidth(r) > maxW {
			rest := ""
			if at := strings.LastIndex(line, " "); at > 0 && r != ' ' {
				line, rest = line[:at], line[at+1:]
			}
			lines = append(lines, line)
			line, w = rest, DisplayWidth(rest)
			if r == ' ' {
				continue
			}
		}
		line += string(r)
		w += RuneWidth(r)
	}
	return append(lines, line)
}
