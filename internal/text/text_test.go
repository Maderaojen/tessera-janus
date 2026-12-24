package text

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Maderaojen/tessera-janus/internal/problem"
)

func TestLanguagesHaveTheSameTextsAndDetails(t *testing.T) {
	details := func(s string) string {
		found := regexp.MustCompile(`{[a-z]+}`).FindAllString(s, -1)
		slices.Sort(found)
		return strings.Join(slices.Compact(found), "")
	}
	en, zh := Of("en").words, Of("zh-TW").words
	for key, s := range en {
		if s == "" || zh[key] == "" || details(s) != details(zh[key]) {
			t.Errorf("%s: %q, %q", key, s, zh[key])
		}
	}
	if len(en) != len(zh) {
		t.Errorf("%d and %d texts", len(en), len(zh))
	}
}

// source is every Go file that is part of the program.
func source(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	for _, dir := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			data, err := os.ReadFile(path)
			all.Write(data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return all.String()
}

func TestEveryUsedTextExistsAndEveryTextIsUsed(t *testing.T) {
	words, code := Of("en").words, source(t)
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:\.Get|\.say|\.ask|problem\.New|problem\.Coded\("[a-z_]+",)\s?\(?"([a-z-]+)"`).FindAllStringSubmatch(code, -1) {
		used[m[1]] = true
		if words[m[1]] == "" {
			t.Errorf("no text %q", m[1])
		}
	}
	if len(used) < 40 {
		t.Errorf("only %d texts found in the source: is the pattern still right?", len(used))
	}
	for key := range words {
		if !strings.Contains(code, `"`+key+`"`) {
			t.Errorf("%q is not used", key)
		}
	}
}

// What a person reads is in locales/, so no other language is in the source.
func TestTheSourceHasNoTextsOfItsOwn(t *testing.T) {
	if found := regexp.MustCompile(`\p{Han}+`).FindString(source(t)); found != "" {
		t.Errorf("%q is in the source", found)
	}
}

func TestLanguageNames(t *testing.T) {
	for given, want := range map[string]string{"zh_TW.UTF-8": "zh-TW", "zh-Hant-TW": "zh-TW", "zh_CN": "en", "en_US": "en", "C": "en", "": "en"} {
		if got := pick(given); got != want {
			t.Errorf("%q gives %s", given, got)
		}
	}
}

func TestTheLanguageOfJanusComesFirst(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	t.Setenv("LANG", "en_US.UTF-8")
	t.Setenv("JANUS_LANG", "zh-TW")
	if got := New().Language; got != "zh-TW" {
		t.Error(got)
	}
	t.Setenv("JANUS_LANG", "")
	if got := New().Language; got != "en" {
		t.Error(got)
	}
}

func TestAValueWithBracesIsSafe(t *testing.T) {
	if got := fill("{a} and {b}", map[string]string{"a": "{b}", "b": "x"}); got != "{b} and x" {
		t.Error(got)
	}
}

func TestAProblemIsToldWithItsCause(t *testing.T) {
	err := problem.New("download-failed").Because(errors.New("no network"))
	if got := Of("en").Error(err); !strings.Contains(got, "no network") || strings.Contains(got, "download-failed") {
		t.Error(got)
	}
	if got := Of("en").Error(errors.New("other")); got != "other" {
		t.Error(got)
	}
}
