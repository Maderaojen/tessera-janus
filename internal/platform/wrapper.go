package platform

import (
	"os"

	"github.com/Maderaojen/tessera-janus/internal/problem"
)

// CheckWrapper reports an error when the command is there and not from Janus.
func CheckWrapper(binDir, command string) error {
	target := WrapperPath(binDir, command)
	if _, err := os.Lstat(target); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !IsJanusWrapper(target) {
		return problem.New("command-not-ours", "file", target)
	}
	return nil
}

func RemoveWrapper(binDir, command string) error {
	if err := CheckWrapper(binDir, command); err != nil {
		return err
	}
	if err := os.Remove(WrapperPath(binDir, command)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
