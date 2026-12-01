//go:build windows

package scanto

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

var (
	netapi32         = windows.NewLazySystemDLL("netapi32.dll")
	procNetShareEnum = netapi32.NewProc("NetShareEnum")
	procNetAPIFree   = netapi32.NewProc("NetApiBufferFree")
)

type shareInfo1 struct {
	Name   *uint16
	Type   uint32
	Remark *uint16
}

// CollectLocalSMB lit la configuration SMB du poste (lecture seule).
func CollectLocalSMB() LocalSMB {
	var l LocalSMB
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\LanmanServer\Parameters`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue("SMB1"); err == nil {
			b := v != 0
			l.ServerSMB1 = &b
		} else {
			// Absente : SMB1 serveur désactivé par défaut sur Windows 10 1709+ (fonctionnalité non installée).
			b := false
			l.ServerSMB1 = &b
		}
		if v, _, err := k.GetIntegerValue("RequireSecuritySignature"); err == nil {
			b := v != 0
			l.ServerSigning = &b
		}
		k.Close()
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\mrxsmb10`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue("Start"); err == nil {
			b := v != 4
			l.ClientSMB1 = &b
		}
		k.Close()
	} else {
		b := false
		l.ClientSMB1 = &b
	}
	if m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT); err == nil {
		if h, err := windows.OpenService(m, windows.StringToUTF16Ptr("LanmanServer"), windows.SERVICE_QUERY_STATUS); err == nil {
			s := &mgr.Service{Name: "LanmanServer", Handle: h}
			if st, err := s.Query(); err == nil {
				l.ServerRunning = st.State == svc.Running
			}
			s.Close()
		}
		windows.CloseServiceHandle(m)
	}
	var buf *byte
	var read, total, resume uint32
	r, _, _ := procNetShareEnum.Call(0, 1, uintptr(unsafe.Pointer(&buf)), 0xFFFFFFFF, uintptr(unsafe.Pointer(&read)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&resume)))
	if r == 0 && buf != nil {
		shares := unsafe.Slice((*shareInfo1)(unsafe.Pointer(buf)), read)
		for i := range shares {
			si := &shares[i]
			n := windows.UTF16PtrToString(si.Name)
			if si.Type == 0 && !strings.HasSuffix(n, "$") {
				l.Shares = append(l.Shares, n)
			}
		}
		_, _, _ = procNetAPIFree.Call(uintptr(unsafe.Pointer(buf)))
	}
	return l
}
