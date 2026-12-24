// Package text looks up what a person reads in locales/.
package text

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"

	"github.com/Maderaojen/tessera-janus/internal/problem"
	"github.com/Maderaojen/tessera-janus/locales"
)

// Languages there are texts for. The first is used when none fits.
var Languages = []string{"en", "zh-TW"}

// Text is every text in one language.
type Text struct {
	Language string
	words    map[string]string
}

// New picks the language: JANUS_LANG, then the terminal's, then the system's.
func New() *Text {
	for _, key := range []string{"JANUS_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(key); v != "" {
			return Of(pick(v))
		}
	}
	return Of(pick(systemLanguage()))
}

func pick(wanted string) string {
	wanted = strings.ToLower(strings.ReplaceAll(wanted, "_", "-"))
	for _, traditional := range []string{"zh-tw", "zh-hk", "zh-mo", "zh-hant"} {
		if strings.HasPrefix(wanted, traditional) {
			return "zh-TW"
		}
	}
	return Languages[0]
}

// Of is the texts of one of Languages.
func Of(language string) *Text { return loaded[language]() }

// loaded reads each language once. Nothing may change what it gives.
var loaded = func() map[string]func() *Text {
	all := map[string]func() *Text{}
	for _, l := range Languages {
		all[l] = sync.OnceValue(func() *Text { return load(l) })
	}
	return all
}()

func load(language string) *Text {
	file, err := locales.Files.ReadFile(language + ".json")
	if err != nil {
		panic(err) // built in, and checked by a test
	}
	var words map[string]string
	if err := json.Unmarshal(file, &words); err != nil {
		panic(err)
	}
	return &Text{language, words}
}

// Get is a text, with {name} replaced from pairs of name and value.
func (t *Text) Get(key string, pairs ...string) string {
	args := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		args[pairs[i]] = pairs[i+1]
	}
	return fill(t.words[key], args)
}

// Error is what to tell a person about err.
func (t *Text) Error(err error) string {
	var p problem.Error
	if !errors.As(err, &p) || t.words[p.Key] == "" {
		return err.Error()
	}
	pairs := p.Args
	if p.Err != nil {
		pairs = append([]string{"reason", t.Error(p.Err)}, pairs...)
	}
	return t.Get(p.Key, pairs...)
}

// fill replaces each {name} once, so a value that holds braces is safe.
func fill(s string, args map[string]string) string {
	var b strings.Builder
	for {
		before, after, ok := strings.Cut(s, "{")
		b.WriteString(before)
		if !ok {
			return b.String()
		}
		name, rest, _ := strings.Cut(after, "}")
		b.WriteString(args[name])
		s = rest
	}
}
