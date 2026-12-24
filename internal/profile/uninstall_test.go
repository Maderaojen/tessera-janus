package profile

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/Maderaojen/tessera-janus/internal/platform"
	"github.com/Maderaojen/tessera-janus/internal/problem"
)

// installed is Janus installed for svc, from a stand-in for the program.
func installed(t *testing.T, svc *Service, tmp string) InstallOptions {
	t.Helper()
	src := filepath.Join(tmp, "built")
	if err := os.WriteFile(src, []byte("program"), 0o755); err != nil {
		t.Fatal(err)
	}
	opts := InstallOptions{DataDir: svc.Paths.DataDir, BinDir: svc.Paths.BinDir, ConfigDir: svc.Paths.ConfigDir, SourceExe: src}
	if _, err := InstallSelf(opts); err != nil {
		t.Fatal(err)
	}
	return opts
}

func TestUninstallKeepsEveryLogin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a stand-in is no program there")
	}
	svc, tmp, _ := setupTestEnv(t)
	opts := installed(t, svc, tmp)
	work := mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	kept := login(t, work.Home)
	mustCreate(t, svc, CreateInput{Provider: "claude", Name: "mine"})
	mine := platform.WrapperPath(svc.Paths.BinDir, "mine")
	other := filepath.Join(opts.DataDir, "notes")
	for _, file := range []string{mine, other} {
		if err := os.WriteFile(file, []byte("#!/bin/sh\n# my own\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	res, err := svc.Uninstall(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Commands, []string{"work"}) || !slices.Equal(res.Kept, []string{mine}) || len(res.Profiles) != 2 {
		t.Errorf("%+v", res)
	}
	for _, file := range []string{kept, mine, other, svc.Paths.ProfilesFile} {
		if _, err := os.Stat(file); err != nil {
			t.Error(err)
		}
	}
	for _, name := range []string{"janus", "janus-cli", "work"} {
		if pathExistsLstat(filepath.Join(svc.Paths.BinDir, name)) {
			t.Errorf("%s is still there", name)
		}
	}
	if pathExistsLstat(filepath.Join(opts.DataDir, "versions")) {
		t.Error("the program is still there")
	}
	if _, err := svc.Uninstall(opts); err != nil {
		t.Errorf("a second time: %v", err)
	}

	// Installed again, the commands of the profiles are back, a person's own file stays.
	installed(t, svc, tmp)
	if back := svc.RestoreCommands(); !slices.Equal(back, []string{"work"}) {
		t.Errorf("back: %v", back)
	}
	if !platform.IsJanusWrapper(platform.WrapperPath(svc.Paths.BinDir, "work")) || platform.IsJanusWrapper(mine) {
		t.Error("the commands are not right")
	}
}

func TestUninstallLeavesWhatAnotherToolManages(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no links there")
	}
	svc, tmp, _ := setupTestEnv(t)
	opts := installed(t, svc, tmp)
	mustCreate(t, svc, CreateInput{Provider: "claude", Name: "work"})
	link := filepath.Join(svc.Paths.BinDir, "janus")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(tmp) // on macOS the folder for temporary files is behind a link
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(real, "elsewhere", "janus")
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Uninstall(opts)
	var p problem.Error
	if !errors.As(err, &p) || p.Key != "uninstall-not-ours" {
		t.Errorf("%v", err)
	}
	if !platform.WrapperReady(svc.Paths.BinDir, "work") || !pathExistsLstat(link) || !pathExistsLstat(filepath.Join(opts.DataDir, "versions")) {
		t.Error("something was removed")
	}
	_, err = InstallSelf(opts)
	if !errors.As(err, &p) || p.Key != "install-managed" || !slices.Contains(p.Args, elsewhere) {
		t.Errorf("%v", err)
	}
}
