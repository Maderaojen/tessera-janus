package validation

import (
	"strings"
	"testing"
)

func TestValidProfileName(t *testing.T) {
	for _, valid := range []string{"work", "side project", "claude-jen", "a.b_c-1"} {
		if !ValidProfileName(valid) {
			t.Errorf("expected valid profile name %q", valid)
		}
	}
	for _, invalid := range []string{"", "../escape", " leading", "trailing ", "a\tb", "a\nb"} {
		if ValidProfileName(invalid) {
			t.Errorf("expected invalid profile name %q", invalid)
		}
	}
}

func TestValidCommandName(t *testing.T) {
	for _, valid := range []string{"work", "janus-claude-work", "a.b_1"} {
		if !ValidCommandName(valid) {
			t.Errorf("expected valid command name %q", valid)
		}
	}
	for _, invalid := range []string{"", "claude work", "../bad", "-dash", "a/b"} {
		if ValidCommandName(invalid) {
			t.Errorf("expected invalid command name %q", invalid)
		}
	}
}

func TestValidProviderName(t *testing.T) {
	for _, valid := range []string{"claude", "codex", "copilot", "agy", "custom-1"} {
		if !ValidProviderName(valid) {
			t.Errorf("expected valid provider name %q", valid)
		}
	}
	for _, invalid := range []string{"", "../evil", "Claude", "a/b", "a b"} {
		if ValidProviderName(invalid) {
			t.Errorf("expected invalid provider name %q", invalid)
		}
	}
}

func TestValidLabelAndPath(t *testing.T) {
	if !ValidLabel("Work Account") {
		t.Error("expected valid label")
	}
	if ValidLabel("   ") || ValidLabel("bad\nlabel") || ValidLabel(string(make([]byte, 81))) {
		t.Error("expected invalid labels to be rejected")
	}
	if !ValidPath("/tmp/janus/work") {
		t.Error("expected valid path")
	}
	for _, bad := range []string{"", "/tmp/a\tb", "/tmp/a\nb", "/tmp/a\rb"} {
		if ValidPath(bad) {
			t.Errorf("expected invalid path %q", bad)
		}
	}
}

func TestCharactersThatDeceive(t *testing.T) {
	for _, bad := range []string{"a\x1b[31mb", "a\x7fb", "a\u009bb", "a\u202eb", "a\u2066b", "a\u200fb", "a\u061cb", "a\u2028b", "a\x9bb"} {
		if ValidLabel(bad) || ValidPath("/tmp/"+bad) || ValidProfileName(bad) || ValidCommandName(bad) {
			t.Errorf("%q is accepted", bad)
		}
	}
	for _, good := range []string{"工作帳號", "café — 1", "עבודה", "👩‍💻"} {
		if !ValidLabel(good) || !ValidPath("/tmp/"+good) {
			t.Errorf("%q is refused", good)
		}
	}
}

func TestALabelIsCountedInCharacters(t *testing.T) {
	if !ValidLabel(strings.Repeat("字", 80)) || ValidLabel(strings.Repeat("字", 81)) {
		t.Error("the limit is 80 characters")
	}
}
