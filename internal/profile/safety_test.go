package profile

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Maderaojen/tessera-janus/internal/config"
)

func TestANewCommandIsNoOtherCommand(t *testing.T) {
	_, tmp, _ := setupTestEnv(t)
	tools := filepath.Join(tmp, "tools")
	providers := filepath.Join(tmp, "config", "providers")
	for _, dir := range []string{tools, providers} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(providers, "extra.json"), []byte(`{"binary":"extra-bin","envVar":"EXTRA_HOME"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	other := "othertool"
	if runtime.GOOS == "windows" {
		other += ".exe"
	}
	if err := os.WriteFile(filepath.Join(tools, other), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	svc, err := NewService()
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})

	for _, command := range []string{
		"Claude", "claude.exe", "CODEX.CMD", "janus", "Janus-CLI", "janus.exe", "janus-cli.cmd",
		"extra", "extra-bin", "Extra-Bin.exe", "othertool", "OtherTool", "Work", "work.cmd",
	} {
		_, err := svc.Create(CreateInput{Provider: "claude", Name: "new", Command: command, ExplicitCommand: true})
		var pe ProtocolError
		if !errors.As(err, &pe) || pe.Code != "command_exists" {
			t.Errorf("%s: %v", command, err)
		}
	}
	if got := svc.DefaultCommand("claude", "othertool"); got != "claude-othertool" {
		t.Errorf("offered %q", got)
	}
	for name, want := range map[string]string{"othertool": "claude-othertool", "Codex": "claude-Codex", "side project": "side-project"} {
		if got := mustCreate(t, svc, CreateInput{Provider: "claude", Name: name}).Command; got != want {
			t.Errorf("%s: command %q, want %q", name, got, want)
		}
	}
}

func TestTheUsualAccountFromAJanusSession(t *testing.T) {
	svc, tmp, _ := setupTestEnv(t)
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	agy := mustCreate(t, svc, CreateInput{Provider: "agy", Name: "google"})
	own := filepath.Join(tmp, "own-choice")
	t.Setenv("CLAUDE_CONFIG_DIR", work.Home+string(filepath.Separator))
	t.Setenv("CODEX_HOME", own)
	if runtime.GOOS != "windows" {
		t.Setenv("HOME", agy.Home)
	}
	env := svc.nativeEnv(os.Environ())
	homes := 0
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		switch name {
		case "CLAUDE_CONFIG_DIR":
			t.Errorf("still in the account of a profile: %s", value)
		case "HOME":
			homes++
			if value == agy.Home || value == "" {
				t.Errorf("HOME=%s", value)
			}
		case "CODEX_HOME":
			if value != own {
				t.Errorf("CODEX_HOME=%s", value)
			}
			homes++
		}
	}
	if homes != 2 {
		t.Errorf("HOME or CODEX_HOME is missing: %d", homes)
	}
}

func TestReinstallAfterTheDataFolderIsGone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no links there")
	}
	tmp := t.TempDir()
	src := filepath.Join(tmp, "built")
	if err := os.WriteFile(src, []byte("program"), 0o755); err != nil {
		t.Fatal(err)
	}
	opts := InstallOptions{DataDir: filepath.Join(tmp, "data"), BinDir: filepath.Join(tmp, "bin"), ConfigDir: filepath.Join(tmp, "config"), SourceExe: src}
	res, err := InstallSelf(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(opts.DataDir); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallSelf(opts); err != nil {
		t.Fatalf("a second time: %v", err)
	}
	if _, err := os.Stat(res.JanusBin); err != nil {
		t.Error(err)
	}
	// A broken link to somewhere else is not ours.
	_ = os.Remove(res.JanusBin)
	if err := os.Symlink(filepath.Join(tmp, "elsewhere", "janus"), res.JanusBin); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallSelf(opts); err == nil {
		t.Error("it replaced a link that is not its own")
	}
}

func TestJanusIsKnownByItsOldAndNewPath(t *testing.T) {
	for pkg, want := range map[string]bool{
		"github.com/sjenwork/tessera-janus/cmd/janus":   true,
		"github.com/Maderaojen/tessera-janus/cmd/janus": true,
		"github.com/Maderaojen/foruli/cmd/lsgr":         false,
		"example.com/janus":                             false,
		"":                                              false,
	} {
		if got := isJanusPath(pkg); got != want {
			t.Errorf("%q: %v", pkg, got)
		}
	}
}

func TestOnlyJanusIsJanus(t *testing.T) {
	tmp := t.TempDir()
	foreign := filepath.Join(tmp, "janus.exe")
	if err := os.WriteFile(foreign, []byte("MZ something else"), 0o755); err != nil {
		t.Fatal(err)
	}
	test, err := os.Executable() // a Go program, but not janus
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{foreign, test} {
		if isJanusProgram(path) {
			t.Errorf("%s is taken for janus", path)
		}
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go to build janus with")
	}
	janus := filepath.Join(tmp, "built.exe")
	build := exec.Command(goTool, "build", "-trimpath", "-ldflags=-s -w", "-o", janus, "../../cmd/janus")
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=windows", "GOARCH=amd64")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !isJanusProgram(janus) {
		t.Error("janus does not know its own program")
	}
}

func TestAPurgeThatCannotRemoveTheCommandKeepsTheData(t *testing.T) {
	svc, _, _ := setupTestEnv(t)
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	kept := login(t, work.Home)
	script := filepath.Join(svc.Paths.BinDir, "work")
	if runtime.GOOS == "windows" {
		script += ".cmd"
	}
	if err := os.WriteFile(script, []byte("#!/bin/sh\n# starts janus run work\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Remove(RemoveInput{Name: "work", Purge: true}); err == nil {
		t.Error("it removed a person's script")
	}
	for _, file := range []string{script, kept} {
		if _, err := os.Stat(file); err != nil {
			t.Error(err)
		}
	}
}

func TestPurgeIsOfferedOnlyWhenItWorks(t *testing.T) {
	svc, _, _ := setupTestEnv(t)
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	mustCreate(t, svc, CreateInput{Provider: "claude", Name: "alone"})
	records, err := svc.Paths.LoadRecords()
	if err != nil {
		t.Fatal(err)
	}
	records = append(records, config.Record{Name: "alias", Provider: "claude", Command: "alias", Home: work.Home})
	if err := svc.Paths.SaveRecordsAtomic(records); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"work": false, "alias": false, "alone": true, "unknown": false} {
		if got := svc.CanPurge(name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
