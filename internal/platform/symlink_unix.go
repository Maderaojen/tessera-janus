//go:build !windows

package platform

import (
	"os"
	"path/filepath"
)

func LinkSkill(source, target string) error {
	info, err := os.Stat(source)
	if err != nil || !info.IsDir() {
		return nil
	}
	if st, err := os.Lstat(target); err == nil {
		if st.Mode()&os.ModeSymlink == 0 {
			return nil
		}
		_ = os.Remove(target)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	return os.Symlink(source, target)
}
