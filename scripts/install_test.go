// Package scripts tests install.sh against made-up releases, and both installers
// against what scripts/build-release.sh built when JANUS_RELEASE names that folder.
package scripts

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/Maderaojen/tessera-janus/internal/version"
)

// program builds Janus under another version, once for each.
var program = func() func(t *testing.T, version string) string {
	var lock sync.Mutex
	built := map[string]string{}
	return func(t *testing.T, version string) string {
		t.Helper()
		lock.Lock()
		defer lock.Unlock()
		if built[version] == "" {
			file := filepath.Join(t.TempDir(), "janus")
			cmd := exec.Command("go", "build", "-ldflags", "-s -w -X github.com/Maderaojen/tessera-janus/internal/version.Version="+version, "-o", file, "../cmd/janus")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			built[version] = string(b)
		}
		return built[version]
	}
}()

// installation is a server with releases and an empty home folder.
type installation struct {
	t               *testing.T
	files           map[string]string // the path under /releases/ -> what is there
	home, path, tmp string
	target          string
	env             []string
	server          string
	askedFor        []string
	name            string
}

func newInstallation(t *testing.T) *installation {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for Linux and macOS")
	}
	home, err := filepath.EvalSymlinks(t.TempDir()) // a link on macOS
	if err != nil {
		t.Fatal(err)
	}
	i := &installation{t: t, files: map[string]string{}, home: home, tmp: t.TempDir(), path: os.Getenv("PATH"),
		target: filepath.Join(home, ".local", "bin", "janus"), name: "janus-" + runtime.GOOS + "-" + runtime.GOARCH}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/releases/")
		i.askedFor = append(i.askedFor, path)
		body, ok := i.files[path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)
	i.server = server.URL + "/releases"
	i.release("latest/download", program(t, "2.0.0"), i.name)
	i.release("download/v1.0.0", program(t, "1.0.0"), i.name)
	return i
}

func (i *installation) release(where, body string, names ...string) {
	sums := ""
	for _, name := range names {
		i.files[where+"/"+name] = body
		sums += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(body)), name)
	}
	i.files[where+"/SHA256SUMS"] = sums
}

func script(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// run gives text to sh as the documented line does.
func (i *installation) run(text string) (string, error) {
	cmd := exec.Command("/bin/sh")
	cmd.Dir, cmd.Stdin = i.home, strings.NewReader(text)
	cmd.Env = append([]string{"HOME=" + i.home, "PWD=" + i.home, "TMPDIR=" + i.tmp, "PATH=" + i.path, "SHELL=/bin/bash", "JANUS_BASE_URL=" + i.server}, i.env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (i *installation) works(says ...string) string {
	i.t.Helper()
	out, err := i.run(script(i.t))
	if err != nil {
		i.t.Fatalf("%v: %s", err, out)
	}
	i.says(out, says...)
	i.tidy()
	return out
}

func (i *installation) stops(says ...string) {
	i.t.Helper()
	out, err := i.run(script(i.t))
	if err == nil {
		i.t.Fatalf("it went on: %s", out)
	}
	i.says(out, says...)
	i.tidy()
}

func (i *installation) says(out string, says ...string) {
	i.t.Helper()
	for _, s := range says {
		if !strings.Contains(out, s) {
			i.t.Errorf("does not say %q:\n%s", s, out)
		}
	}
}

func (i *installation) tidy() {
	i.t.Helper()
	if left, _ := os.ReadDir(i.tmp); len(left) > 0 {
		i.t.Errorf("left behind: %v", left)
	}
}

func (i *installation) version() string {
	i.t.Helper()
	out, err := exec.Command(i.target, "--version").Output()
	if err != nil {
		i.t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// put writes a file and the folders it is in.
func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func holds(t *testing.T, file, want string) {
	t.Helper()
	if got, err := os.ReadFile(file); err != nil || string(got) != want {
		t.Errorf("%s has %q, %v", file, got, err)
	}
}

func TestInstallsThenUpdatesAndKeepsProfiles(t *testing.T) {
	i := newInstallation(t)
	i.env = []string{"JANUS_VERSION=v1.0.0"}
	startup := "~/.bashrc"
	if runtime.GOOS == "darwin" {
		startup = "~/.bash_profile"
	}
	i.works("Janus 1.0.0 is installed", "not on your PATH", startup, `export PATH="`+filepath.Dir(i.target)+`:$PATH"`, "Next: janus add")
	if v := i.version(); v != "1.0.0" {
		t.Error(v)
	}
	if left, _ := os.ReadDir(i.home); len(left) != 1 {
		t.Errorf("more than .local in the home folder: %v", left)
	}

	put(t, filepath.Join(i.home, "tools", "claude"), "#!/bin/sh\necho \"account $CLAUDE_CONFIG_DIR\"\n")
	create := exec.Command(i.target, "manage", "create", "--provider", "claude", "--name", "work")
	create.Env = []string{"HOME=" + i.home, "PATH=" + filepath.Join(i.home, "tools") + ":/usr/bin:/bin"}
	if out, err := create.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	i.env = nil
	i.works("Janus 2.0.0 is installed")
	if v := i.version(); v != "2.0.0" {
		t.Error(v)
	}
	work := exec.Command(filepath.Join(filepath.Dir(i.target), "work"))
	work.Env = create.Env
	if out, err := work.CombinedOutput(); err != nil || !strings.Contains(string(out), "account "+i.home) {
		t.Errorf("the profile does not start any more: %v: %s", err, out)
	}
}

func TestSaysNothingAboutPathWhenItIsThere(t *testing.T) {
	i := newInstallation(t)
	i.path = filepath.Dir(i.target) + ":" + i.path
	if out := i.works(); strings.Contains(out, "PATH") || strings.Contains(out, "another janus") {
		t.Error(out)
	}
}

func TestSaysWhenAnotherJanusIsFoundFirst(t *testing.T) {
	i := newInstallation(t)
	other := filepath.Join(i.home, "go", "bin", "janus")
	put(t, other, "#!/bin/sh\n")
	i.path = filepath.Dir(other) + ":" + filepath.Dir(i.target) + ":" + i.path
	i.works("another janus first: " + other)
}

func TestInstallsToAnotherFolder(t *testing.T) {
	i := newInstallation(t)
	i.target = filepath.Join(i.home, "my programs", "janus")
	i.env = []string{"JANUS_BIN_DIR=my programs"}
	i.works(filepath.Dir(i.target))
	if v := i.version(); v != "2.0.0" {
		t.Error(v)
	}
}

func TestStopsWhenTheDownloadIsNotWhatItShouldBe(t *testing.T) {
	for name, c := range map[string]struct {
		damage func(i *installation)
		says   string
	}{
		"another checksum": {func(i *installation) { i.files["latest/download/"+i.name] += "x" }, "checksum of the download is wrong"},
		"cut off":          {func(i *installation) { i.files["latest/download/"+i.name] = i.files["latest/download/"+i.name][:1000] }, "checksum of the download is wrong"},
		"not in the list":  {func(i *installation) { i.files["latest/download/SHA256SUMS"] = "0  other\n" }, "SHA256SUMS does not list janus-"},
		"no list":          {func(i *installation) { delete(i.files, "latest/download/SHA256SUMS") }, "could not be downloaded"},
		"no release":       {func(i *installation) { clear(i.files) }, "could not be downloaded"},
	} {
		t.Run(name, func(t *testing.T) {
			i := newInstallation(t)
			i.env = []string{"JANUS_VERSION=1.0.0"}
			i.works()
			i.env = nil
			c.damage(i)
			i.stops("Janus was not installed: ", c.says)
			if v := i.version(); v != "1.0.0" {
				t.Errorf("now it is %s", v)
			}
		})
	}
}

func TestReplacesOnlyItsOwnProgram(t *testing.T) {
	for _, name := range []string{"janus", "janus-cli"} {
		t.Run("another "+name, func(t *testing.T) {
			i := newInstallation(t)
			other := filepath.Join(filepath.Dir(i.target), name)
			put(t, other, "something else")
			i.stops(other+" is there already", "Move or delete it")
			holds(t, other, "something else")
		})
		t.Run(name+" managed by another tool", func(t *testing.T) {
			i := newInstallation(t)
			managed := filepath.Join(i.home, "managed", "janus")
			put(t, managed, "managed")
			link := filepath.Join(filepath.Dir(i.target), name)
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(managed, link); err != nil {
				t.Fatal(err)
			}
			i.stops(link+" is a link to", managed, "with that tool")
			if to, _ := os.Readlink(link); to != managed {
				t.Error("the link was changed")
			}
			holds(t, managed, "managed")
		})
	}
}

// commands makes a folder with only these programs, some of them made up.
func (i *installation) commands(real string, made map[string]string) {
	i.t.Helper()
	i.path = i.t.TempDir()
	for _, name := range strings.Fields(real) {
		at, err := exec.LookPath(name)
		if err != nil {
			i.t.Fatal(err)
		}
		if err := os.Symlink(at, filepath.Join(i.path, name)); err != nil {
			i.t.Fatal(err)
		}
	}
	for name, body := range made {
		put(i.t, filepath.Join(i.path, name), "#!/bin/sh\n"+body+"\n")
	}
}

const tools = "awk chmod curl mkdir mktemp mv rm "

func uname(system, processor string) map[string]string {
	return map[string]string{
		"uname":  `if [ "$1" = -s ]; then echo ` + system + `; else echo ` + processor + `; fi`,
		"sysctl": "exit 1",
		// The names differ between systems; what they do is the real thing.
		"sha256sum": `if [ -x /usr/bin/shasum ]; then exec /usr/bin/shasum -a 256; else exec /usr/bin/sha256sum; fi`,
	}
}

func TestChoosesTheProgramForTheComputer(t *testing.T) {
	translated := uname("Darwin", "x86_64")
	translated["sysctl"] = "echo 1"
	for want, made := range map[string]map[string]string{
		"janus-linux-amd64":  uname("Linux", "x86_64"),
		"janus-linux-arm64":  uname("Linux", "aarch64"),
		"janus-darwin-amd64": uname("Darwin", "x86_64"),
		"janus-darwin-arm64": translated,
	} {
		i := newInstallation(t)
		// Another system's program does not run here, so each file is this one's.
		i.release("latest/download", program(t, "2.0.0"), "janus-linux-amd64", "janus-linux-arm64", "janus-darwin-amd64", "janus-darwin-arm64")
		i.commands(tools, made)
		i.works()
		if got := strings.Join(i.askedFor, " "); got != "latest/download/SHA256SUMS latest/download/"+want {
			t.Errorf("%s: asked for %s", want, got)
		}
	}
}

func TestStopsOnAComputerItCannotServe(t *testing.T) {
	without := uname("Linux", "x86_64")
	delete(without, "sha256sum")
	for says, c := range map[string]struct {
		tools string
		made  map[string]string
	}{
		"no Janus for FreeBSD":         {tools, uname("FreeBSD", "amd64")},
		"no Janus for riscv64":         {tools, uname("Linux", "riscv64")},
		"install.ps1 | iex":            {tools, uname("MINGW64_NT-10.0", "x86_64")},
		"sha256sum, shasum or openssl": {tools, without},
		"it needs curl":                {strings.Replace(tools, "curl", "", 1), uname("Linux", "x86_64")},
	} {
		i := newInstallation(t)
		i.release("latest/download", program(t, "2.0.0"), i.name, "janus-linux-amd64") // what c.made says it is
		i.commands(c.tools, c.made)
		i.stops("Janus was not installed: ", says)
		if _, err := os.Lstat(i.target); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: something was installed", says)
		}
	}
}

func TestACutOffScriptRunsNothing(t *testing.T) {
	i := newInstallation(t)
	whole := strings.TrimRight(script(t), "\n")
	last := strings.LastIndexByte(whole, '\n') + 1
	call := last + strings.IndexByte(whole[last:], ' ') // after it, only arguments are missing
	for end, r := range whole {
		if r != '\n' && (end <= last || end >= call) {
			continue
		}
		out, _ := i.run(whole[:end])
		if left, _ := os.ReadDir(i.home); len(left) > 0 || len(i.askedFor) > 0 {
			t.Fatalf("cut off after %q it ran: %s", whole[max(0, end-40):end], out)
		}
	}
}

// unwrapped is out without spaces and |: PowerShell breaks its errors into lines
// anywhere and draws a border beside them.
func unwrapped(out string) string {
	return strings.NewReplacer("|", "", " ", "", "\r", "", "\n", "").Replace(out)
}

// TestRealRelease runs the documented line on this computer with the files
// scripts/build-release.sh made. For machines that are thrown away afterwards: on
// Windows it changes the person's PATH.
func TestRealRelease(t *testing.T) {
	folder := os.Getenv("JANUS_RELEASE")
	if folder == "" {
		t.Skip("JANUS_RELEASE names no folder")
	}
	files := http.StripPrefix("/latest/download/", http.FileServer(http.Dir(folder)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream") // as GitHub does
		files.ServeHTTP(w, r)
	}))
	defer server.Close()

	lines := map[string][]string{"sh": {"sh", "-c", "curl -fsSL " + server.URL + "/latest/download/install.sh | sh"}}
	ending := ""
	if runtime.GOOS == "windows" {
		ending = ".exe"
		line := "irm " + server.URL + "/latest/download/install.ps1 | iex"
		lines = map[string][]string{
			"Windows PowerShell": {"powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", line},
			"PowerShell 7":       {"pwsh", "-NoProfile", "-Command", line},
		}
	}
	for shell, line := range lines {
		t.Run(shell, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			janus := filepath.Join(bin, "janus"+ending)
			env := append(os.Environ(), "JANUS_BASE_URL="+server.URL, "JANUS_BIN_DIR="+bin, "NO_COLOR=1",
				"JANUS_DATA_DIR="+filepath.Join(dir, "data"), "JANUS_CONFIG_DIR="+filepath.Join(dir, "config"))
			run := func(name string, args ...string) (string, error) {
				cmd := exec.Command(name, args...)
				cmd.Env = env
				out, err := cmd.CombinedOutput()
				t.Logf("%s", out)
				return string(out), err
			}
			for i := 0; i < 2; i++ { // installs, then updates
				out, err := run(line[0], line[1:]...)
				if want := "Janus " + version.Version + " is installed"; err != nil || !strings.Contains(unwrapped(out), unwrapped(want)) {
					t.Fatalf("%v, or it does not say %q", err, want)
				}
			}
			if out, err := run(janus, "--version"); err != nil || strings.TrimSpace(out) != version.Version {
				t.Errorf("%v: %s", err, out)
			}
			if _, err := run(janus, "uninstall", "--yes"); err != nil {
				t.Error(err)
			}
			for _, name := range []string{"janus" + ending, "janus-cli" + ending} {
				if _, err := os.Lstat(filepath.Join(bin, name)); err == nil {
					t.Errorf("%s is still there after janus uninstall", name)
				}
			}
			// Another program with that name stays.
			put(t, janus, "something else")
			if out, err := run(line[0], line[1:]...); err == nil || !strings.Contains(unwrapped(out), "notfromJanus'sinstaller") {
				t.Errorf("%v: %s", err, out)
			}
			holds(t, janus, "something else")
		})
	}
}
