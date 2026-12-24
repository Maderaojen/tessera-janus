package profile

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Maderaojen/tessera-janus/internal/platform"
	"github.com/Maderaojen/tessera-janus/internal/problem"
	"github.com/Maderaojen/tessera-janus/internal/version"
)

type InstallOptions struct {
	DataDir   string
	BinDir    string
	ConfigDir string
	SourceExe string
}

type InstallResult struct {
	ReleaseDir  string
	JanusBin    string
	JanusCLIBin string
}

func InstallSelf(opts InstallOptions) (InstallResult, error) {
	if opts.DataDir == "" || opts.DataDir == "/" {
		return InstallResult{}, problem.New("install-folder-invalid", "path", opts.DataDir)
	}
	if opts.BinDir == "" {
		return InstallResult{}, problem.New("install-folder-invalid", "path", opts.BinDir)
	}
	src := opts.SourceExe
	if src == "" {
		var err error
		src, err = os.Executable()
		if err != nil {
			return InstallResult{}, err
		}
	}
	if resolved, err := filepath.EvalSymlinks(src); err == nil {
		src = resolved
	}

	dataDir, err := filepath.Abs(opts.DataDir)
	if err != nil {
		return InstallResult{}, err
	}
	binDir, err := filepath.Abs(opts.BinDir)
	if err != nil {
		return InstallResult{}, err
	}

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return InstallResult{}, err
	}
	_ = os.Chmod(dataDir, 0o700)
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return InstallResult{}, err
	}

	var out InstallResult
	err = platform.WithFileLock(filepath.Join(dataDir, ".install.lock"), func() error {
		exeName, cliName := programNames()
		for _, name := range []string{exeName, cliName} {
			if err := assertSafeInstallTarget(filepath.Join(binDir, name), dataDir, opts.ConfigDir); err != nil {
				return err
			}
		}

		digest, err := fileSHA256Short(src)
		if err != nil {
			return err
		}
		versionsDir := filepath.Join(dataDir, "versions")
		if err := os.MkdirAll(versionsDir, 0o755); err != nil {
			return err
		}
		releaseDir := filepath.Join(versionsDir, version.Version+"-"+digest)
		if _, err := os.Stat(releaseDir); os.IsNotExist(err) {
			stage, err := os.MkdirTemp(versionsDir, ".install-*")
			if err != nil {
				return err
			}
			cleanup := true
			defer func() {
				if cleanup {
					_ = os.RemoveAll(stage)
				}
			}()
			stageBin := filepath.Join(stage, "bin")
			if err := os.MkdirAll(stageBin, 0o755); err != nil {
				return err
			}
			if err := copyFile(src, filepath.Join(stageBin, exeName), 0o755); err != nil {
				return err
			}
			if err := os.Rename(stage, releaseDir); err != nil {
				return err
			}
			cleanup = false
		}

		currentDir := filepath.Join(dataDir, "current")
		releaseBin := filepath.Join(releaseDir, "bin", exeName)
		janusTarget := filepath.Join(binDir, exeName)
		cliTarget := filepath.Join(binDir, cliName)

		if runtime.GOOS == "windows" {
			_ = os.MkdirAll(filepath.Join(currentDir, "bin"), 0o755)
			currentBin := filepath.Join(currentDir, "bin", exeName)
			if err := copyFile(releaseBin, currentBin, 0o755); err != nil {
				return err
			}
			if err := copyFile(currentBin, janusTarget, 0o755); err != nil {
				return err
			}
			if err := copyFile(currentBin, cliTarget, 0o755); err != nil {
				return err
			}
		} else {
			if err := replaceSymlinkAtomic(releaseDir, currentDir); err != nil {
				return err
			}
			currentBin := filepath.Join(currentDir, "bin", exeName)
			if err := replaceSymlinkAtomic(currentBin, janusTarget); err != nil {
				return err
			}
			if err := replaceSymlinkAtomic(currentBin, cliTarget); err != nil {
				return err
			}
		}

		out = InstallResult{
			ReleaseDir:  releaseDir,
			JanusBin:    janusTarget,
			JanusCLIBin: cliTarget,
		}
		return nil
	})
	return out, err
}

func programNames() (exe, cli string) {
	if runtime.GOOS == "windows" {
		return "janus.exe", "janus-cli.exe"
	}
	return "janus", "janus-cli"
}

func assertSafeInstallTarget(target, dataDir, configDir string) error {
	info, err := os.Lstat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if runtime.GOOS == "windows" {
		if !isJanusProgram(target) {
			return problem.New("install-foreign", "file", target)
		}
		return nil
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return problem.New("install-foreign", "file", target)
	}
	// The link is broken when the data folder was deleted: where it points decides.
	real, err := os.Readlink(target)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(real) {
		real = filepath.Join(filepath.Dir(target), real)
	}
	real = resolved(real)
	if IsUnder(real, dataDir) {
		return nil
	}
	if configDir != "" && IsUnder(real, filepath.Join(configDir, "bin")) {
		return nil
	}
	return problem.New("install-managed", "file", target, "target", real)
}

// isJanusProgram reports whether path is a janus. On Windows the commands are
// copies, and what Go writes into a program is all there is to tell them by.
func isJanusProgram(path string) bool {
	info, err := buildinfo.ReadFile(path)
	return err == nil && isJanusPath(info.Path)
}

// isJanusPath knows janus under any owner: before 0.5.0 it was built as
// github.com/sjenwork/tessera-janus.
func isJanusPath(pkg string) bool {
	return strings.HasSuffix(pkg, "/tessera-janus/cmd/janus")
}

// IsUnder reports whether target is parent or in it.
func IsUnder(target, parent string) bool {
	tAbs, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	pAbs, err := filepath.Abs(parent)
	if err != nil {
		return false
	}
	if rp, err := filepath.EvalSymlinks(pAbs); err == nil {
		pAbs = rp
	}
	rel, err := filepath.Rel(pAbs, tAbs)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

func replaceSymlinkAtomic(target, link string) error {
	parent := filepath.Dir(link)
	tmp, err := os.CreateTemp(parent, ".janus-link-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(tmpName)
	if err := os.Symlink(target, tmpName); err != nil {
		return err
	}
	if err := os.Rename(tmpName, link); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func fileSHA256Short(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".janus-bin-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		// Windows does not replace a program that runs, such as the janus that
		// waits for an open session, but lets it be moved away.
		if moveAway(dst) != nil {
			return err
		}
		if err := os.Rename(tmpName, dst); err != nil {
			return err
		}
	}
	cleanup = false
	return nil
}

// moveAway takes a program out of its folder. What still runs goes to the
// folder for temporary files.
func moveAway(file string) error {
	err := os.Remove(file)
	if err == nil || os.IsNotExist(err) || runtime.GOOS != "windows" {
		return err
	}
	dir, tmpErr := os.MkdirTemp("", "janus-old-*")
	if tmpErr != nil {
		return err
	}
	return os.Rename(file, filepath.Join(dir, filepath.Base(file)))
}
