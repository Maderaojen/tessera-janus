//go:build darwin || linux

package provider

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallScripts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	marker := filepath.Join(dir, "marker")
	t.Setenv("JANUS_TEST_MARKER", marker)
	fake := filepath.Join(dir, "curl")
	for _, id := range []string{"claude", "codex"} {
		if err := os.WriteFile(fake, []byte("#!/bin/sh\necho ': > \"$JANUS_TEST_MARKER\"'\nexit 1\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if Install(id) == nil {
			t.Fatal("failed download accepted")
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatal("partial script executed")
		}
		if err := os.WriteFile(fake, []byte("#!/bin/sh\necho ': > \"$JANUS_TEST_MARKER\"'\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := Install(id); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
	if Install("unknown") == nil {
		t.Fatal("unknown provider accepted")
	}
}
