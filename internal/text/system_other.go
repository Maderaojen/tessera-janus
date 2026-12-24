//go:build !windows && !darwin

package text

// systemLanguage: elsewhere the variables are all there is.
func systemLanguage() string { return "" }
