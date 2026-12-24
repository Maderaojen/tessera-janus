package scripts

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The private values here are put together, because the check reads this file too.
func TestPrivateDataIsFound(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a check for contributors, run with bash")
	}
	const noreply = "1+a@users.noreply.github.com"
	home, mail := "/ho"+"me/realname/x", "real.name@"+"mail.test.org"
	for name, c := range map[string]struct {
		file, author, committer, message string
		bad                              bool
	}{
		"nothing":              {"see /home/me/x, ~/x and git@github.com:a/b.git", noreply, noreply, "fine", false},
		"a home folder":        {home, noreply, noreply, "fine", true},
		"at the end of a line": {"/Us" + "ers/realname", noreply, noreply, "fine", true},
		"on Windows":           {`C:\Us` + `ers\realname\x`, noreply, noreply, "fine", true},
		"beside a made-up one": {"/home/me/x " + home, noreply, noreply, "fine", true},
		"an address":           {"ask " + mail, noreply, noreply, "fine", true},
		"the author":           {"x", mail, noreply, "fine", true},
		"the committer":        {"x", noreply, mail, "fine", true},
		"the message":          {"x", noreply, noreply, "from " + home, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			git := func(args ...string) {
				t.Helper()
				cmd := exec.Command("git", args...)
				cmd.Dir = dir
				cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/local/bin:/opt/homebrew/bin", "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1",
					"GIT_AUTHOR_NAME=a", "GIT_COMMITTER_NAME=a", "GIT_AUTHOR_EMAIL=" + c.author, "GIT_COMMITTER_EMAIL=" + c.committer}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v: %s", args, err, out)
				}
			}
			git("init", "-q")
			put(t, filepath.Join(dir, "file"), c.file+"\n")
			git("add", "file")
			git("commit", "-q", "-m", c.message)
			script, err := filepath.Abs("check-private.sh")
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(script, dir)
			out, err := cmd.CombinedOutput()
			if (err != nil) != c.bad {
				t.Errorf("%v: %s", err, out)
			}
			if strings.Contains(string(out), "realname") || strings.Contains(string(out), mail) {
				t.Errorf("it shows what it found: %s", out)
			}
		})
	}
}
