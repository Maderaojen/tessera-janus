package provider

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/Maderaojen/tessera-janus/internal/problem"
)

// Only built-in providers with a documented standalone installer are supported.
func InstallURL(id string) string {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return ""
	}
	switch id {
	case "claude":
		return "https://claude.ai/install.sh"
	case "codex":
		return "https://chatgpt.com/codex/install.sh"
	}
	return ""
}

func Install(id string) error {
	url := InstallURL(id)
	if url == "" {
		return problem.New("tool-by-hand", "tool", id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	file, err := os.CreateTemp("", "janus-setup-*.sh")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	download := exec.CommandContext(ctx, "curl", "-q", "-fsSL", "--proto", "=https", "--max-time", "90", url)
	download.Stdout = file
	download.Stderr = os.Stderr
	err = download.Run()
	closeErr := file.Close()
	if err != nil {
		return problem.New("download-failed").Because(err)
	}
	if closeErr != nil {
		return closeErr
	}
	shell := "sh"
	if id == "claude" {
		shell = "bash"
	}
	cmd := exec.CommandContext(ctx, shell, file.Name())
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return problem.New("tool-install-failed").Because(err)
	}
	return nil
}
