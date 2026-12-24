package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The test binary is also janus, so the tests see what a person or a program
// calling it sees.
func TestMain(m *testing.M) {
	if os.Getenv("JANUS_TEST_AS_JANUS") == "1" {
		os.Exit(runMain(os.Args))
	}
	os.Exit(m.Run())
}

type box struct {
	t      *testing.T
	dir    string
	config string
	env    []string
}

// newBox is a home of its own with fake AI tools that say how they were started.
func newBox(t *testing.T) *box {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake tools are shell scripts")
	}
	dir := t.TempDir()
	tools := filepath.Join(dir, "tools")
	for _, d := range []string{tools, filepath.Join(dir, "home")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tool := range []string{"claude", "codex", "copilot", "agy"} {
		script := "#!/bin/sh\necho \"" + tool + " config=$CLAUDE_CONFIG_DIR args=$*\"\n"
		if err := os.WriteFile(filepath.Join(tools, tool), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b := &box{t: t, dir: dir, config: filepath.Join(dir, "config")}
	b.env = []string{
		"JANUS_TEST_AS_JANUS=1", "HOME=" + filepath.Join(dir, "home"), "PATH=" + tools + ":/usr/bin:/bin",
		"JANUS_CONFIG_DIR=" + b.config, "JANUS_BIN_DIR=" + filepath.Join(dir, "bin"), "JANUS_DATA_DIR=" + filepath.Join(dir, "data"),
	}
	return b
}

func (b *box) janus(args ...string) (stdout, stderr string, code int) {
	b.t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = b.env
	cmd.Stdin = strings.NewReader("y\n") // what is piped in must never confirm anything
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		b.t.Fatal(err)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

func (b *box) must(args ...string) string {
	b.t.Helper()
	out, errOut, code := b.janus(args...)
	if code != 0 {
		b.t.Fatalf("janus %v: %d %s", args, code, errOut)
	}
	return out
}

func (b *box) write(name, content string) string {
	b.t.Helper()
	file := filepath.Join(b.config, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		b.t.Fatal(err)
	}
	return file
}

func (b *box) work() { b.must("manage", "create", "--provider", "claude", "--name", "work") }

func errorCode(t *testing.T, out string) string {
	t.Helper()
	var answer struct{ Error struct{ Code string } }
	if err := json.Unmarshal([]byte(out), &answer); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	return answer.Error.Code
}
func TestABadProviderFileStopsNoAccount(t *testing.T) {
	b := newBox(t)
	b.work()
	bad := b.write("providers/broken.json", "{")
	override := b.write("providers/claude.json", `{"binary": 1}`)
	for _, args := range [][]string{{"run", "work"}, {"list"}, {"doctor"}, {"manage", "list"}} {
		out, errOut, code := b.janus(args...)
		if code != 0 || !strings.Contains(out, "work") && args[0] != "run" {
			t.Errorf("%v: %d %q %q", args, code, out, errOut)
		}
		if !strings.Contains(errOut, bad) || !strings.Contains(errOut, override) {
			t.Errorf("%v does not name the files: %q", args, errOut)
		}
	}
}

func TestABadRegistryLineStopsOnlyItself(t *testing.T) {
	b := newBox(t)
	b.work()
	b.must("manage", "create", "--provider", "claude", "--name", "other")
	file := filepath.Join(b.config, "profiles.tsv")
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	first, rest, _ := strings.Cut(string(good), "\n")
	damaged := first + "\nhalf a line\nx\tclaude\tx\t\n" + rest
	b.write("profiles.tsv", damaged)

	for _, args := range [][]string{{"run", "other"}, {"list"}, {"list", "--json"}, {"paths", "--json"}, {"paths"}, {"doctor"}} {
		out, errOut, code := b.janus(args...)
		if code != 0 || !strings.Contains(out, "other") {
			t.Errorf("%v: %d %q %q", args, code, out, errOut)
		}
		if !strings.Contains(errOut, file) || !strings.Contains(errOut, "line 2, 3") {
			t.Errorf("%v does not name file and line: %q", args, errOut)
		}
		if len(args) == 2 && args[1] == "--json" && !json.Valid([]byte(out)) {
			t.Errorf("%v: not JSON: %q", args, out)
		}
	}
	for _, args := range [][]string{{"remove", "work"}, {"import", "claude", "new", b.dir}} {
		if _, errOut, code := b.janus(args...); code == 0 || !strings.Contains(errOut, file) {
			t.Errorf("%v: %d %q", args, code, errOut)
		}
	}
	for _, args := range [][]string{{"list"}, {"create", "--provider", "claude", "--name", "new"}, {"remove", "--name", "work"}} {
		out, _, code := b.janus(append([]string{"manage"}, args...)...)
		if got := errorCode(t, out); code == 0 || got != "invalid_registry" {
			t.Errorf("manage %v: %d %q", args, code, out)
		}
	}
	if now, _ := os.ReadFile(file); string(now) != damaged {
		t.Errorf("it was written: %q", now)
	}
}

func TestManageAnswersInJSONWithoutAHome(t *testing.T) {
	b := newBox(t)
	b.env = append(b.env, "HOME=")
	out, _, code := b.janus("manage", "list")
	if got := errorCode(t, out); code == 0 || got != "operation_failed" {
		t.Errorf("%d %q", code, out)
	}
}

func TestDamagedLabelsAreNamed(t *testing.T) {
	b := newBox(t)
	b.work()
	file := b.write("labels.json", "{oops")
	if out, errOut, code := b.janus("list"); code != 0 || !strings.Contains(out, "work") || !strings.Contains(errOut, file) {
		t.Errorf("list: %d %q", code, errOut)
	}
	if err := os.MkdirAll(filepath.Join(b.dir, "old", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, errOut, code := b.janus("import", "claude", "new", filepath.Join(b.dir, "old")); code == 0 || !strings.Contains(errOut, file) {
		t.Errorf("import: %d %q", code, errOut)
	}
}

func TestImportNeedsAFolderWithSomethingInIt(t *testing.T) {
	b := newBox(t)
	empty := filepath.Join(b.dir, "empty")
	if err := os.Mkdir(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	file := b.write("file", "x")
	for _, path := range []string{"", filepath.Join(b.dir, "typo"), empty, file} {
		_, errOut, code := b.janus("import", "claude", "old", path)
		if code == 0 || !strings.Contains(errOut, path) {
			t.Errorf("import %q: %d %q", path, code, errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(b.dir, "typo")); err == nil {
		t.Error("the mistyped folder was made")
	}
	b.must("manage", "create", "--provider", "claude", "--name", "made", "--path", filepath.Join(b.dir, "new"))
	b.write("old/settings.json", "{}")
	b.must("import", "claude", "old", filepath.Join(b.config, "old"))
}

func TestRunDoesNotStartAnEmptyAccount(t *testing.T) {
	b := newBox(t)
	b.work()
	home := filepath.Join(b.config, "profiles", "work")
	if out := b.must("run", "work", "-p", "hi"); out != "claude config="+home+" args=-p hi\n" {
		t.Errorf("%q", out)
	}
	if err := os.RemoveAll(home); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := b.janus("run", "work")
	if code == 0 || out != "" || !strings.Contains(errOut, home) {
		t.Errorf("%d %q %q", code, out, errOut)
	}
}

func TestDoctorNamesLoginVariables(t *testing.T) {
	b := newBox(t)
	b.work()
	b.env = append(b.env, "GITHUB_TOKEN=secret-0")
	if out := b.must("doctor"); strings.Contains(out, "GITHUB_TOKEN") {
		t.Errorf("there is no copilot profile: %q", out)
	}
	for _, id := range []string{"codex", "copilot", "agy"} {
		b.must("manage", "create", "--provider", id, "--name", "my "+id)
	}
	b.env = append(b.env, "ANTHROPIC_API_KEY=secret-1", "CLAUDE_CODE_OAUTH_TOKEN=secret-2", "ANTHROPIC_AUTH_TOKEN=",
		"CODEX_API_KEY=secret-3", "GH_TOKEN=secret-4", "AGY_ADC_AUTH=secret-5")
	out, errOut, code := b.janus("doctor")
	all := out + errOut
	for _, name := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "CODEX_API_KEY", "GH_TOKEN", "AGY_ADC_AUTH"} {
		if !strings.Contains(all, name) {
			t.Errorf("%s is not named: %q", name, all)
		}
	}
	if code != 0 || strings.Contains(all, "secret") || strings.Contains(all, "ANTHROPIC_AUTH_TOKEN") {
		t.Errorf("%d %q", code, all)
	}
	if out, errOut, _ := b.janus("run", "work"); errOut != "" || strings.Count(out, "\n") != 1 {
		t.Errorf("run says more: %q %q", out, errOut)
	}
}

func TestOddCharactersNeverReachTheTerminal(t *testing.T) {
	b := newBox(t)
	b.write("profiles.tsv", "a\x1b[2Jb\tclaude\tc\u009bm\t/tmp/\u202egnp\n")
	for _, args := range [][]string{{"list"}, {"paths"}, {"doctor"}, {"run", "\x1b[2J"}, {"remove", "a\x1b[2Jb"}} {
		out, errOut, _ := b.janus(args...)
		if strings.ContainsAny(out+errOut, "\x1b\u009b\u202e") {
			t.Errorf("%v: %q %q", args, out, errOut)
		}
	}
}

func TestHelpInBothLanguages(t *testing.T) {
	b := newBox(t)
	for _, language := range []string{"en", "zh_TW.UTF-8"} {
		b.env = append(b.env, "LANG="+language)
		all := b.must("--help")
		for command, lines := range usages {
			if !strings.Contains(all, "\n  "+command+" ") {
				t.Errorf("%s: --help does not name %s", language, command)
			}
			help := b.must(command, "--help")
			if !strings.Contains(help, lines[0]) || help != b.must("help", command) {
				t.Errorf("%s: %s: %q", language, command, help)
			}
			if chinese := strings.ContainsRune(help, '用'); chinese != (language != "en") {
				t.Errorf("%s: %s is in the other language: %q", language, command, help)
			}
		}
	}
}

func TestAWrongCommandLineChangesNothing(t *testing.T) {
	b := newBox(t)
	b.work()
	for _, args := range [][]string{{}, {"nope"}, {"list", "--jsn"}, {"paths", "x"}, {"remove", "--force", "work"}, {"remove", "work", "x"},
		{"import", "claude"}, {"add", "x"}, {"doctor", "x"}, {"install", "--x"}, {"uninstall", "x"}, {"uninstall"}, {"remove", "--purge", "work"}} {
		if out, errOut, code := b.janus(args...); code != 1 || out != "" || errOut == "" {
			t.Errorf("%v: %d %q %q", args, code, out, errOut)
		}
	}
	if out := b.must("run", "work"); !strings.Contains(out, "claude config=") {
		t.Errorf("%q", out)
	}
}

// What programs read is the same in every language.
func TestJSONAndPathsAreNotTranslated(t *testing.T) {
	b := newBox(t)
	b.work()
	for _, args := range [][]string{{"list", "--json"}, {"paths", "--json"}, {"paths"}, {"manage", "list"}, {"manage", "capabilities"}} {
		b.env = append(b.env, "JANUS_LANG=en")
		en := b.must(args...)
		b.env = append(b.env, "JANUS_LANG=zh-TW")
		if zh := b.must(args...); zh != en {
			t.Errorf("%v: %q, %q", args, en, zh)
		}
	}
}

func TestInstallAndUninstall(t *testing.T) {
	b := newBox(t)
	b.work()
	b.must("install")
	program := filepath.Join(b.dir, "bin", "janus")
	if _, err := os.Stat(program); err != nil {
		t.Fatal(err)
	}
	out := b.must("uninstall", "--yes")
	if !strings.Contains(out, b.config) || !strings.Contains(out, "work") {
		t.Errorf("it does not say what is left and what is gone: %q", out)
	}
	if _, err := os.Lstat(program); err == nil {
		t.Error("the program is still there")
	}
	if out := b.must("install"); !strings.Contains(out, "work") {
		t.Errorf("the command is not back: %q", out)
	}
	if out := b.must("run", "work"); !strings.Contains(out, "claude config=") {
		t.Errorf("%q", out)
	}
}

func TestRemoveSaysHowToUseTheProfileAgain(t *testing.T) {
	b := newBox(t)
	b.must("manage", "create", "--provider", "claude", "--name", "side project")
	out := b.must("remove", "side project")
	want := "janus import claude 'side project' '" // the folder has a space too
	if !strings.Contains(out, want) {
		t.Fatalf("%q", out)
	}
	b.must("import", "claude", "side project", filepath.Join(b.config, "profiles", "side project"))
	b.must("remove", "--purge", "--yes", "side project")
	if _, err := os.Stat(filepath.Join(b.config, "profiles", "side project")); err == nil {
		t.Error("not deleted after it was used again")
	}
}

// The first example of both READMEs is what Janus says.
func TestTheReadmesShowWhatListSays(t *testing.T) {
	b := newBox(t)
	for _, tool := range []string{"agy", "copilot"} {
		if err := os.Remove(filepath.Join(b.dir, "tools", tool)); err != nil {
			t.Fatal(err)
		}
	}
	b.env = append(b.env, "JANUS_CONFIG_DIR=")
	for _, p := range [][2]string{{"work", "claude"}, {"personal", "claude"}, {"client", "codex"}} {
		b.must("manage", "create", "--provider", p[1], "--name", p[0])
	}
	for file, language := range map[string]string{"README.md": "en", "README.zh-TW.md": "zh-TW"} {
		readme, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		b.env = append(b.env, "JANUS_LANG="+language)
		if want := "```text\n$ janus list\n" + b.must("list") + "```\n"; !strings.Contains(string(readme), want) {
			t.Errorf("%s does not have:\n%s", file, want)
		}
	}
}
