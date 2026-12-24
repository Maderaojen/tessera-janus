//go:build darwin

package ui

import (
	"syscall"
	"unsafe"
)

func getTermSize(fd uintptr) (TermSize, bool) {
	var ws struct {
		Row    uint16
		Col    uint16
		Xpixel uint16
		Ypixel uint16
	}
	const tiocgwinsz = 0x40087468
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(tiocgwinsz), uintptr(unsafe.Pointer(&ws)))
	if errno != 0 || ws.Col == 0 || ws.Row == 0 {
		return TermSize{Width: 80, Height: 24}, false
	}
	return TermSize{Width: int(ws.Col), Height: int(ws.Row)}, true
}
