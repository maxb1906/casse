//go:build windows

package mire

import (
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procShowWindow               = user32.NewProc("ShowWindow")
)

// moveSelfTo place la fenêtre principale de Mire sur le rectangle d'un
// écran (coordonnées du bureau, pixels physiques).
func moveSelfTo(x, y, w, h int) error {
	self := windows.GetCurrentProcessId()
	var hwnd uintptr
	cb := syscall.NewCallback(func(h, lp uintptr) uintptr {
		var pid uint32
		_, _, _ = procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
		if pid == self {
			if v, _, _ := procIsWindowVisible.Call(h); v != 0 {
				hwnd = h
				return 0
			}
		}
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
	if hwnd == 0 {
		return errors.New("fenêtre introuvable")
	}
	const swRestore, swpShowWindow, swpNoZOrder = 9, 0x0040, 0x0004
	_, _, _ = procShowWindow.Call(hwnd, swRestore)
	if r, _, err := procSetWindowPos.Call(hwnd, 0, uintptr(int32(x)), uintptr(int32(y)), uintptr(w), uintptr(h), swpShowWindow|swpNoZOrder); r == 0 {
		return err
	}
	return nil
}
