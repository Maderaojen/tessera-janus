package text

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// systemLanguage is asked only when the terminal says nothing about it.
func systemLanguage() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLocale").Output()
	return strings.TrimSpace(string(out))
}
