//go:build windows

package scanner

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetKeyboardLayoutName = windows.NewLazySystemDLL("user32.dll").NewProc("GetKeyboardLayoutNameW")

// CurrentKLID renvoie l'identifiant de la disposition clavier active (« 0000080C »).
func CurrentKLID() string {
	buf := make([]uint16, 9)
	r, _, _ := procGetKeyboardLayoutName.Call(uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}
