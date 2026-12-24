package text

import (
	"syscall"
	"unsafe"
)

// systemLanguage is the language and region set in Windows, such as zh-TW.
func systemLanguage() string {
	var name [85]uint16 // LOCALE_NAME_MAX_LENGTH
	call := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")
	if call.Find() != nil {
		return ""
	}
	if n, _, _ := call.Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name))); n == 0 {
		return ""
	}
	return syscall.UTF16ToString(name[:])
}
