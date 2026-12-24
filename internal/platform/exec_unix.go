//go:build !windows

package platform

import "syscall"

func ExecCommand(binary string, args []string, env []string) error {
	argv := make([]string, 0, 1+len(args))
	argv = append(argv, binary)
	argv = append(argv, args...)
	return syscall.Exec(binary, argv, env)
}
