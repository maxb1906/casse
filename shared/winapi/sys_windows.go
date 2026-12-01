//go:build windows

package winapi

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// System renvoie les informations du poste.
func System() SystemInfo {
	si := SystemInfo{}
	si.Hostname, _ = os.Hostname()
	v := windows.RtlGetVersion()
	si.Server = v.ProductType != 1 // VER_NT_WORKSTATION
	si.Build = fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	si.OS = ProductName(v.MajorVersion, v.MinorVersion, v.BuildNumber, si.Server) + " (" + si.Build + ")"
	si.User = os.Getenv("USERDOMAIN") + `\` + os.Getenv("USERNAME")
	si.Elevated = IsElevated()
	return si
}

// IsElevated indique si le processus a un jeton élevé.
func IsElevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// OpenPath ouvre un fichier ou un dossier avec l'application associée.
func OpenPath(path string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, p, nil, nil, windows.SW_SHOWNORMAL)
}
