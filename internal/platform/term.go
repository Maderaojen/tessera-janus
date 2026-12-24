package platform

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/validation"
)

func IsTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func MatchSelection(query string, items []string) (string, bool) {
	for _, it := range items {
		if it == query {
			return it, true
		}
	}
	if query == "" {
		return "", false
	}
	for _, it := range items {
		if strings.HasPrefix(it, query) {
			return it, true
		}
	}
	for _, it := range items {
		if strings.Contains(it, query) {
			return it, true
		}
	}
	return "", false
}

// SelectItem lets a person choose. ask is how the numbered list asks for a number.
func SelectItem(prompt, ask string, items []string) (string, error) {
	if len(items) == 0 {
		return "", errors.New("no items to select")
	}
	shown := make([]string, len(items))
	for i, item := range items {
		shown[i] = validation.Printable(item)
	}
	if !IsTerminal(os.Stdin) {
		reader := bufio.NewReader(os.Stdin)
		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}
		line = strings.TrimRight(line, "\r\n")
		if chosen, ok := MatchSelection(line, items); ok {
			return chosen, nil
		}
		return "", errors.New("no selection matched")
	}

	if fzfPath, err := exec.LookPath("fzf"); err == nil && runtime.GOOS != "windows" {
		cmd := exec.Command(fzfPath, "--prompt="+prompt+" > ", "--reverse", "--height=~50%", "--info=inline", "--no-multi")
		cmd.Stdin = strings.NewReader(strings.Join(shown, "\n") + "\n")
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			return "", err
		}
		if i := slices.Index(shown, strings.TrimSpace(string(out))); i >= 0 {
			return items[i], nil
		}
		return "", errors.New("cancelled")
	}

	return selectNumbered(prompt, ask, items, shown)
}

func selectNumbered(prompt, ask string, items, shown []string) (string, error) {
	fmt.Fprintln(os.Stderr, prompt)
	for i, item := range shown {
		fmt.Fprintf(os.Stderr, "  %2d) %s\n", i+1, item)
	}
	fmt.Fprint(os.Stderr, ask)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return "", errors.New("cancelled")
	}
	idx, err := strconv.Atoi(line)
	if err != nil || idx < 1 || idx > len(items) {
		return "", errors.New("invalid selection")
	}
	return items[idx-1], nil
}
