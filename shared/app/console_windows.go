//go:build windows

package app

import (
	"os"

	"golang.org/x/sys/windows"
)

// attachConsole rattache l'exe (sous-système GUI) à la console du processus
// parent pour que le mode CLI écrive dans l'invite de commandes. Les
// redirections existantes (fichier, tube) sont conservées.
func attachConsole() {
	const attachParent = ^uint32(0) // ATTACH_PARENT_PROCESS
	k := windows.NewLazySystemDLL("kernel32.dll")
	r, _, _ := k.NewProc("AttachConsole").Call(uintptr(attachParent))
	if r == 0 {
		return
	}
	fix := func(std uint32, f **os.File, name string, mode int) {
		h, err := windows.GetStdHandle(std)
		if err == nil && h != 0 && h != windows.InvalidHandle {
			if t, _ := windows.GetFileType(h); t != windows.FILE_TYPE_UNKNOWN {
				return // déjà redirigé
			}
		}
		if nf, err := os.OpenFile(name, mode, 0); err == nil {
			*f = nf
		}
	}
	fix(windows.STD_OUTPUT_HANDLE, &os.Stdout, "CONOUT$", os.O_WRONLY)
	fix(windows.STD_ERROR_HANDLE, &os.Stderr, "CONOUT$", os.O_WRONLY)
	fix(windows.STD_INPUT_HANDLE, &os.Stdin, "CONIN$", os.O_RDONLY)
}
