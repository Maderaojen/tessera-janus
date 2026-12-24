//go:build !windows && !linux && !darwin

package ui

func getTermSize(_ uintptr) (TermSize, bool) {
	return TermSize{Width: 80, Height: 24}, false
}
