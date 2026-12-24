//go:build !windows

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/problem"
)

const wrapperMarker = "# janus-wrapper"

func WrapperPath(binDir, command string) string {
	return filepath.Join(binDir, command)
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func WriteWrapper(binDir, command, janusExe, profile string) error {
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	target := WrapperPath(binDir, command)
	if _, err := os.Lstat(target); err == nil {
		return problem.Coded("command_exists", "command-there", "file", target)
	}
	content := fmt.Sprintf("#!/usr/bin/env sh\n%s\nexec %s run %s \"$@\"\n",
		wrapperMarker, shellSingleQuote(janusExe), shellSingleQuote(profile))
	tmp, err := os.CreateTemp(binDir, ".janus-cmd-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// os.Link is atomic and refuses to overwrite an existing entry or follow symlinks.
	return os.Link(tmpName, target)
}

// earlierWrapper is the whole file that the versions before the Go one wrote,
// without a marker: `add` with double quotes, first under the name acp, and
// `manage create` with quotes only where the shell needs them.
var earlierWrapper = func() *regexp.Regexp {
	word := func(path, end string) string {
		return `(?:"` + path + `[^"\n]*` + end + `"|'` + path + `(?:[^'\n]|'"'"')*` + end + `'|` + path + `[\w@%+=:,./-]*` + end + `)`
	}
	return regexp.MustCompile(`\A#!/usr/bin/env bash\nexec ` + word("/", "/(?:janus|acp)") + ` run ` + word("", "") + ` "\$@"\n\z`)
}()

// IsJanusWrapper reports whether Janus wrote the file, not whether it uses Janus.
func IsJanusWrapper(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	lines := strings.SplitN(string(data), "\n", 3)
	return len(lines) == 3 && strings.HasPrefix(lines[0], "#!") && lines[1] == wrapperMarker ||
		earlierWrapper.Match(data)
}

func WrapperReady(binDir, command string) bool {
	target := WrapperPath(binDir, command)
	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode().Perm()&0o111 != 0
}
