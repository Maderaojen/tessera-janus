package profile

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/Maderaojen/tessera-janus/internal/config"
	"github.com/Maderaojen/tessera-janus/internal/platform"
	"github.com/Maderaojen/tessera-janus/internal/problem"
	"github.com/Maderaojen/tessera-janus/internal/validation"
)

type UninstallResult struct {
	// Commands is the account commands that were removed.
	Commands []string
	// Kept is the files at the place of an account command that Janus did not write.
	Kept []string
	// Profiles still have their data and stay registered.
	Profiles []config.Record
}

// CanUninstall refuses when the program is not from Janus's own installer.
func (s *Service) CanUninstall(opts InstallOptions) error {
	exe, cli := programNames()
	for _, name := range []string{exe, cli} {
		target := filepath.Join(opts.BinDir, name)
		if err := assertSafeInstallTarget(target, opts.DataDir, opts.ConfigDir); err != nil {
			return problem.New("uninstall-not-ours", "file", target)
		}
	}
	records, err := s.Records()
	for _, r := range records {
		if holds(filepath.Join(opts.DataDir, "versions"), r.Home) {
			return problem.New("uninstall-holds-data", "path", r.Home)
		}
	}
	return err
}

// Uninstall removes the program and the account commands Janus wrote. The
// settings folder, with the logins and conversations, is not touched.
func (s *Service) Uninstall(opts InstallOptions) (UninstallResult, error) {
	var out UninstallResult
	if err := s.CanUninstall(opts); err != nil {
		return out, err
	}
	records, err := s.Records()
	if err != nil {
		return out, err
	}
	out.Profiles = records
	for _, r := range records {
		file := platform.WrapperPath(s.Paths.BinDir, r.Command)
		if !pathExistsLstat(file) {
			continue
		}
		if platform.CheckWrapper(s.Paths.BinDir, r.Command) != nil {
			out.Kept = append(out.Kept, file)
			continue
		}
		if err := platform.RemoveWrapper(s.Paths.BinDir, r.Command); err != nil {
			return out, err
		}
		out.Commands = append(out.Commands, r.Command)
	}

	exe, cli := programNames()
	for _, name := range []string{cli, exe} {
		if err := moveAway(filepath.Join(opts.BinDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return out, err
		}
	}
	return out, removeVersions(opts.DataDir, exe)
}

// removeVersions deletes what InstallSelf made in dataDir, and nothing else that
// may be there.
func removeVersions(dataDir, exe string) error {
	versions := filepath.Join(dataDir, "versions")
	entries, err := os.ReadDir(versions)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		dir := filepath.Join(versions, entry.Name())
		if entry.IsDir() && pathExistsLstat(filepath.Join(dir, "bin", exe)) {
			if err := os.RemoveAll(dir); err != nil {
				return err
			}
		}
	}
	current := filepath.Join(dataDir, "current")
	if info, err := os.Lstat(current); err == nil {
		if info.IsDir() { // on Windows a folder with a copy
			_ = moveAway(filepath.Join(current, "bin", exe))
			_ = os.Remove(filepath.Join(current, "bin"))
		}
		_ = os.Remove(current)
	}
	_ = os.Remove(filepath.Join(dataDir, ".install.lock"))
	// Only when they are empty now.
	_ = os.Remove(versions)
	_ = os.Remove(dataDir)
	return nil
}

// RestoreCommands writes the account commands that are gone, as they are after
// an uninstall, and gives their names.
func (s *Service) RestoreCommands() []string {
	records, _ := s.Records()
	var restored []string
	for _, r := range records {
		info, err := os.Stat(r.Home)
		if err != nil || !info.IsDir() || !validation.ValidCommandName(r.Command) ||
			pathExistsLstat(platform.WrapperPath(s.Paths.BinDir, r.Command)) {
			continue
		}
		if _, err := exec.LookPath(r.Command); err == nil {
			continue // another program has the name now
		}
		if platform.WriteWrapper(s.Paths.BinDir, r.Command, s.resolveJanusExecutable(), r.Name) == nil {
			restored = append(restored, r.Command)
		}
	}
	return restored
}
