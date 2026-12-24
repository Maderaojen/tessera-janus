//go:build windows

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
	if _, err := os.Lstat(target); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	// On Windows without Developer Mode, symlink creation may fail with privilege errors;
	// keep profile creation non-fatal just like optional skill linking.
	_ = os.Symlink(source, target)
	return nil
}
