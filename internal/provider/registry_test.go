package provider

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltinRegistryAndExternalOverride(t *testing.T) {
	tmp := t.TempDir()
	cfgDir := filepath.Join(tmp, "config")
	extDir := filepath.Join(cfgDir, "providers")
	if err := os.MkdirAll(extDir, 0o700); err != nil {
		t.Fatal(err)
	}
	custom := `{"binary":"quux","binaryEnv":"JANUS_QUUX_BIN","isolationMode":"env","envVar":"QUUX_HOME","nativeHome":".quux"}`
	if err := os.WriteFile(filepath.Join(extDir, "quux.json"), []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}

	reg, err := LoadRegistry("", cfgDir)
	if err != nil {
		t.Fatalf("LoadRegistry failed: %v", err)
	}
	for _, expected := range []string{"agy", "claude", "codex", "copilot", "quux"} {
		if _, ok := reg.Get(expected); !ok {
			t.Errorf("missing expected provider %q", expected)
		}
	}
	if _, ok := reg.Get("../evil"); ok {
		t.Error("path traversal provider name must not resolve")
	}
}

func TestAgyHomeIsolationPreservesXDGAndGitConfig(t *testing.T) {
	tmp := t.TempDir()
	realHome := filepath.Join(tmp, "real")
	profileHome := filepath.Join(tmp, "profile")
	if err := os.MkdirAll(realHome, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realHome, ".gitconfig"), []byte("[user]\n\tname = Test\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	reg, err := LoadRegistry("", "")
	if err != nil {
		t.Fatal(err)
	}
	agy, ok := reg.Get("agy")
	if !ok {
		t.Fatal("missing agy provider")
	}
	env := agy.BuildLaunchEnv([]string{"PATH=/usr/bin", "HOME=" + realHome}, realHome, profileHome)
	envMap := make(map[string]string, len(env))
	for _, item := range env {
		k, v, _ := strings.Cut(item, "=")
		envMap[k] = v
	}

	if envMap["HOME"] != profileHome {
		t.Errorf("HOME = %q, want %q", envMap["HOME"], profileHome)
	}
	if envMap["XDG_CONFIG_HOME"] != filepath.Join(realHome, ".config") {
		t.Errorf("XDG_CONFIG_HOME = %q", envMap["XDG_CONFIG_HOME"])
	}
	if envMap["GIT_CONFIG_GLOBAL"] != filepath.Join(realHome, ".gitconfig") {
		t.Errorf("GIT_CONFIG_GLOBAL = %q", envMap["GIT_CONFIG_GLOBAL"])
	}

	conv, err := agy.ConversationRoot(profileHome, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(profileHome, ".gemini", "antigravity-cli", "conversations"); conv != want {
		t.Errorf("ConversationRoot = %q, want %q", conv, want)
	}
}

func TestConversationRootBlocksTraversal(t *testing.T) {
	spec := Spec{ID: "evil", Binary: "evil", EnvVar: "EVIL_HOME", IsolationMode: "env", ConversationSubdir: "../../outside"}
	if _, err := spec.ConversationRoot("/tmp/profile", false); err == nil {
		t.Error("expected traversal ConversationSubdir to fail")
	}
}
