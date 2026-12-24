// Package problem is what went wrong, as a key of locales/ and its details. The
// words, and their language, are chosen where it is shown.
package problem

import "strings"

type Error struct {
	// Code is the fixed code `janus manage` answers with, or "" when it has none.
	Code string
	Key  string
	// Args is pairs of detail name and value.
	Args []string
	// Err is the cause, shown where the text has {reason}.
	Err error
}

// Error is for logs. People get the text of Key.
func (e Error) Error() string {
	parts := append([]string{e.Key}, e.Args...)
	if e.Err != nil {
		parts = append(parts, e.Err.Error())
	}
	return strings.Join(parts, " ")
}

func (e Error) Unwrap() error { return e.Err }

func New(key string, pairs ...string) Error { return Error{Key: key, Args: pairs} }

func Coded(code, key string, pairs ...string) Error {
	return Error{Code: code, Key: key, Args: pairs}
}

// Because is e with its cause.
func (e Error) Because(err error) Error {
	e.Err = err
	return e
}
