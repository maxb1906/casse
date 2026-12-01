//go:build windows

package spooler

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/maxb1906/casse/pkg/eventlog"
)

// WinOps implémente Ops sur le poste local.
type WinOps struct{}

func openSpooler(access uint32) (*mgr.Service, func(), error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, nil, err
	}
	h, err := windows.OpenService(m, windows.StringToUTF16Ptr("Spooler"), access)
	if err != nil {
		windows.CloseServiceHandle(m)
		return nil, nil, err
	}
	s := &mgr.Service{Name: "Spooler", Handle: h}
	return s, func() { s.Close(); windows.CloseServiceHandle(m) }, nil
}

func waitState(ctx context.Context, s *mgr.Service, want svc.State) error {
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err != nil {
			return err
		}
		if st.State == want {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return fmt.Errorf("délai dépassé en attendant l'état %d du spouleur", want)
}

// StopSpooler arrête le service.
func (WinOps) StopSpooler(ctx context.Context) error {
	s, closeFn, err := openSpooler(windows.SERVICE_STOP | windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return err
	}
	defer closeFn()
	if st, err := s.Query(); err == nil && st.State == svc.Stopped {
		return nil
	}
	if _, err := s.Control(svc.Stop); err != nil {
		return err
	}
	return waitState(ctx, s, svc.Stopped)
}

// StartSpooler démarre le service.
func (WinOps) StartSpooler(ctx context.Context) error {
	s, closeFn, err := openSpooler(windows.SERVICE_START | windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return err
	}
	defer closeFn()
	if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return err
	}
	return waitState(ctx, s, svc.Running)
}

// SpoolerRunning indique si le service tourne.
func (WinOps) SpoolerRunning() bool {
	s, closeFn, err := openSpooler(windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	defer closeFn()
	st, err := s.Query()
	return err == nil && st.State == svc.Running
}

// SpoolDir renvoie le dossier du spouleur.
func (WinOps) SpoolDir() string { return SpoolDirectory() }

// CancelJob annule un travail (JOB_CONTROL_DELETE).
func (WinOps) CancelJob(printer string, id uint32) error {
	h, err := openPrinter(printer)
	if err != nil {
		return err
	}
	defer procClosePrinter.Call(uintptr(h))
	const jobControlDelete = 5
	r, _, err := procSetJob.Call(uintptr(h), uintptr(id), 0, 0, jobControlDelete)
	if r == 0 {
		return err
	}
	return nil
}

type printerDefaults struct {
	Datatype      *uint16
	DevMode       uintptr
	DesiredAccess uint32
}

// DeleteQueue supprime une file (PRINTER_ALL_ACCESS).
func (WinOps) DeleteQueue(name string) error {
	const printerAllAccess = 0x000F000C
	pd := printerDefaults{DesiredAccess: printerAllAccess}
	var h windows.Handle
	r, _, err := procOpenPrinter.Call(uintptr(unsafe.Pointer(ptr16(name))), uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&pd)))
	if r == 0 {
		return err
	}
	defer procClosePrinter.Call(uintptr(h))
	r, _, err = procDeletePrinter.Call(uintptr(h))
	if r == 0 {
		return err
	}
	return nil
}

// ExportQueue exporte la configuration restaurable de la file via
// printui.dll (/Ss : paramètres et DEVMODE), en plus du JSON écrit par le plan.
func (WinOps) ExportQueue(name, dir string) ([]string, error) {
	f := dir + `\file.printui.dat`
	cmd := exec.Command("rundll32.exe", "printui.dll,PrintUIEntry", "/Ss", "/n", name, "/a", f, "d", "g", "u", "r", "p")
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("export printui : %w", err)
	}
	return []string{f}, nil
}

// DeletePort supprime un port par le module PrintManagement (Remove-PrinterPort).
func (WinOps) DeletePort(name string) error {
	esc := strings.ReplaceAll(name, "'", "''")
	out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Remove-PrinterPort -Name '"+esc+"' -ErrorAction Stop").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w : %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// KillIsolationHosts termine les processus PrintIsolationHost.exe (le
// spouleur les relance à la demande).
func (WinOps) KillIsolationHosts() (int, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	n := 0
	var firstErr error
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if !strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), "PrintIsolationHost.exe") {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pe.ProcessID)
		if err != nil {
			firstErr = err
			continue
		}
		if err := windows.TerminateProcess(h, 1); err != nil && firstErr == nil {
			firstErr = err
		} else {
			n++
		}
		windows.CloseHandle(h)
	}
	return n, firstErr
}

// EnableOperationalLog active PrintService/Operational.
func (WinOps) EnableOperationalLog() error {
	return eventlog.New().SetChannelEnabled("Microsoft-Windows-PrintService/Operational", true)
}

// NewOps renvoie les opérations réelles.
func NewOps() Ops { return WinOps{} }
