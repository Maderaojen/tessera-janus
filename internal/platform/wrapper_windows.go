//go:build windows

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/problem"
)

const wrapperMarker = ":: janus-wrapper"

func WrapperPath(binDir, command string) string {
	if strings.HasSuffix(strings.ToLower(command), ".cmd") {
		return filepath.Join(binDir, command)
	}
	return filepath.Join(binDir, command+".cmd")
}

func cmdQuote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func WriteWrapper(binDir, command, janusExe, profile string) error {
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	target := WrapperPath(binDir, command)
	if _, err := os.Lstat(target); err == nil {
		return problem.Coded("command_exists", "command-there", "file", target)
	}
	content := fmt.Sprintf("@echo off\r\n%s\r\n%s run %s %%*\r\n",
		wrapperMarker, cmdQuote(janusExe), cmdQuote(profile))
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(content)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(target)
		return writeErr
	}
	return closeErr
}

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
	return len(lines) == 3 && strings.TrimSuffix(lines[1], "\r") == wrapperMarker
}

func WrapperReady(binDir, command string) bool {
	target := WrapperPath(binDir, command)
	info, err := os.Stat(target)
	return err == nil && !info.IsDir()
}
