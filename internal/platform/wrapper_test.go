//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyOwnWrappersAreRemoved(t *testing.T) {
	dir := t.TempDir()
	if err := WriteWrapper(dir, "now", "/opt/it's/janus", "side project"); err != nil {
		t.Fatal(err)
	}
	now, err := os.ReadFile(filepath.Join(dir, "now"))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		content string
		own     bool
	}{
		"now":            {string(now), true},
		"now, edited":    {"#!/bin/sh\n# janus-wrapper\nexport A=1\nexec janus run work \"$@\"\n", true},
		"0.2, manage":    {"#!/usr/bin/env bash\nexec /home/me/.local/bin/janus run work \"$@\"\n", true},
		"0.2, quoted":    {"#!/usr/bin/env bash\nexec '/home/me/it'\"'\"'s me/bin/janus' run 'side project' \"$@\"\n", true},
		"with an option": {"#!/usr/bin/env bash\nexec /home/me/.local/bin/janus run work --model x \"$@\"\n", false},
		"two programs":   {"#!/usr/bin/env bash\nexec /bin/echo; /home/me/janus run work \"$@\"\n", false},
		"0.2, add":       {"#!/usr/bin/env bash\nexec \"/home/me/.local/bin/janus\" run \"side project\" \"$@\"\n", true},
		"called acp":     {"#!/usr/bin/env bash\nexec \"/home/me/.local/bin/acp\" run \"work\" \"$@\"\n", true},
		"mentions it":    {"#!/bin/sh\n# starts janus with my run options\nexec janus run work --model x \"$@\"\n", false},
		"more than 0.2":  {"#!/usr/bin/env bash\nexport A=1\nexec \"/home/me/.local/bin/janus\" run \"work\" \"$@\"\n", false},
		"other program":  {"#!/usr/bin/env bash\nexec \"/opt/janus/bin/other\" run \"work\" \"$@\"\n", false},
		"quotes marker":  {"#!/bin/sh\necho x\ngrep '# janus-wrapper' ~/bin/*\n", false},
	} {
		file := filepath.Join(dir, "cmd")
		if err := os.WriteFile(file, []byte(c.content), 0o755); err != nil {
			t.Fatal(err)
		}
		err := RemoveWrapper(dir, "cmd")
		_, statErr := os.Stat(file)
		if gone := statErr != nil; gone != c.own || (err == nil) != c.own {
			t.Errorf("%s: gone %v, %v", name, gone, err)
		}
	}
}
