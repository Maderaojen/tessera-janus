package scripts

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/Maderaojen/tessera-janus/internal/version"
)

func TestOnlyTheTagOfThisVersionHasNotes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("releases are made on Linux")
	}
	out, err := exec.Command("./release-notes.sh", "v"+version.Version).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) == "" || strings.Contains(string(out), "## ") {
		t.Errorf("%v: %s", err, out)
	}
	for _, tag := range []string{version.Version, "v0.0.1", "v" + version.Version + "-x"} {
		if out, err := exec.Command("./release-notes.sh", tag).Output(); err == nil || len(out) > 0 {
			t.Errorf("%s: %s", tag, out)
		}
	}
}
