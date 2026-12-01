//go:build windows

package serial

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	ntdll                        = windows.NewLazySystemDLL("ntdll.dll")
	procNtQuerySystemInformation = ntdll.NewProc("NtQuerySystemInformation")
	procNtQueryObject            = ntdll.NewProc("NtQueryObject")
)

const (
	systemExtendedHandleInformation = 64
	objectNameInformation           = 1
	statusInfoLengthMismatch        = 0xC0000004
)

type handleEntry struct {
	Object           uintptr
	UniqueProcessID  uintptr
	HandleValue      uintptr
	GrantedAccess    uint32
	CreatorBackTrace uint16
	ObjectTypeIndex  uint16
	HandleAttributes uint32
	Reserved         uint32
}

// deviceMap : « \Device\Serial0 » → « COM1 ».
func deviceMap() map[string]string {
	m := map[string]string{}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err != nil {
		return m
	}
	defer k.Close()
	names, _ := k.ReadValueNames(0)
	for _, n := range names {
		if v, _, err := k.GetStringValue(n); err == nil {
			m[strings.ToLower(n)] = v
		}
	}
	return m
}

func enablePrivilege(name string) {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return
	}
	defer tok.Close()
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(name), &luid); err != nil {
		return
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	_ = windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil)
}

func objectName(h windows.Handle) string {
	type result struct{ s string }
	ch := make(chan result, 1)
	go func() {
		buf := make([]byte, 2048)
		var n uint32
		r, _, _ := procNtQueryObject.Call(uintptr(h), objectNameInformation, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n)))
		if r != 0 {
			ch <- result{}
			return
		}
		us := (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0]))
		ch <- result{us.String()}
	}()
	select {
	case r := <-ch:
		return r.s
	case <-time.After(300 * time.Millisecond):
		return "" // NtQueryObject peut bloquer sur certains objets : on abandonne
	}
}

func processPath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// Holders cherche les processus qui détiennent un port COM (vide : tous).
// Nécessite les droits administrateur pour voir les processus des autres
// utilisateurs et des services.
func Holders(port string) ([]Holder, error) {
	enablePrivilege("SeDebugPrivilege")
	dm := deviceMap()
	size := uint32(1 << 20)
	var buf []byte
	for i := 0; i < 8; i++ {
		buf = make([]byte, size)
		var need uint32
		r, _, _ := procNtQuerySystemInformation.Call(systemExtendedHandleInformation, uintptr(unsafe.Pointer(&buf[0])), uintptr(size), uintptr(unsafe.Pointer(&need)))
		if r == 0 {
			break
		}
		if uint32(r) != statusInfoLengthMismatch {
			return nil, errors.New("NtQuerySystemInformation a échoué")
		}
		size = max(size*2, need+65536)
	}
	count := *(*uintptr)(unsafe.Pointer(&buf[0]))
	entries := unsafe.Slice((*handleEntry)(unsafe.Pointer(&buf[2*unsafe.Sizeof(uintptr(0))])), count)
	self := windows.GetCurrentProcessId()
	me := windows.CurrentProcess()
	procs := map[uint32]windows.Handle{}
	defer func() {
		for _, h := range procs {
			windows.CloseHandle(h)
		}
	}()
	var out []Holder
	seen := map[string]bool{}
	for _, e := range entries {
		pid := uint32(e.UniqueProcessID)
		if pid == self || pid <= 4 {
			continue
		}
		ph, ok := procs[pid]
		if !ok {
			h, err := windows.OpenProcess(windows.PROCESS_DUP_HANDLE, false, pid)
			if err != nil {
				procs[pid] = 0
				continue
			}
			procs[pid], ph = h, h
		}
		if ph == 0 {
			continue
		}
		var dup windows.Handle
		if err := windows.DuplicateHandle(ph, windows.Handle(e.HandleValue), me, &dup, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
			continue
		}
		ft, _ := windows.GetFileType(dup)
		if ft != windows.FILE_TYPE_CHAR {
			windows.CloseHandle(dup)
			continue
		}
		name := objectName(dup)
		windows.CloseHandle(dup)
		com := dm[strings.ToLower(name)]
		if com == "" || (port != "" && !strings.EqualFold(com, port)) {
			continue
		}
		key := com + "|" + strconv.FormatUint(uint64(pid), 10)
		if seen[key] {
			continue
		}
		seen[key] = true
		p := processPath(pid)
		out = append(out, Holder{PID: pid, Name: filepath.Base(p), Path: p, Device: name, Port: com})
	}
	return out, nil
}

// InUse indique si un port est déjà ouvert (accès refusé à l'ouverture).
func InUse(port string) bool {
	p, err := windows.UTF16PtrFromString(`\\.\` + port)
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
	}
	windows.CloseHandle(h)
	return false
}
