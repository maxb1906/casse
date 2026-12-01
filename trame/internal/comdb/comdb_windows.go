//go:build windows

package comdb

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/maxb1906/casse/pkg/winapi"
)

const comDBKey = `SYSTEM\CurrentControlSet\Control\COM Name Arbiter`

// Collect lit ComDB, les ports présents et les périphériques fantômes.
func Collect() *State {
	s := &State{Elevated: winapi.IsElevated()}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, comDBKey, registry.QUERY_VALUE); err == nil {
		s.Bitmap, _, err = k.GetBinaryValue("ComDB")
		if err != nil {
			s.Error = err.Error()
		}
		k.Close()
	} else {
		s.Error = err.Error()
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE); err == nil {
		names, _ := k.ReadValueNames(0)
		for _, n := range names {
			if v, _, err := k.GetStringValue(n); err == nil {
				s.Present = append(s.Present, v)
			}
		}
		k.Close()
	}
	present := map[string]bool{}
	if set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, 0, ""); err == nil {
		for i := 0; ; i++ {
			d, err := set.EnumDeviceInfo(i)
			if err != nil {
				break
			}
			if id, err := set.DeviceInstanceID(d); err == nil {
				present[strings.ToUpper(id)] = true
			}
		}
		set.Close()
	}
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return s
	}
	defer set.Close()
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			break
		}
		id, err := set.DeviceInstanceID(d)
		if err != nil || present[strings.ToUpper(id)] {
			continue
		}
		up := strings.ToUpper(id)
		if !strings.HasPrefix(up, "USB\\") && !strings.HasPrefix(up, "FTDIBUS\\") && !strings.HasPrefix(up, "USBSTOR\\") &&
			!strings.HasPrefix(up, "HID\\") && !strings.HasPrefix(up, "BTHENUM\\") && !strings.HasPrefix(up, "ACPI\\PNP0501") {
			continue
		}
		ph := Phantom{InstanceID: id}
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_FRIENDLYNAME); err == nil {
			ph.Name, _ = v.(string)
		}
		if ph.Name == "" {
			if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_DEVICEDESC); err == nil {
				ph.Name, _ = v.(string)
			}
		}
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_CLASS); err == nil {
			ph.Class, _ = v.(string)
		}
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Enum\`+id+`\Device Parameters`, registry.QUERY_VALUE); err == nil {
			ph.PortName, _, _ = k.GetStringValue("PortName")
			k.Close()
		}
		s.Phantoms = append(s.Phantoms, ph)
	}
	return s
}

// WinOps implémente Ops.
type WinOps struct{}

// NewOps renvoie les opérations réelles.
func NewOps() Ops { return WinOps{} }

// RemoveDevice désinstalle un périphérique (DIF_REMOVE).
func (WinOps) RemoveDevice(instanceID string) error {
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return err
	}
	defer set.Close()
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			return fmt.Errorf("périphérique introuvable : %s", instanceID)
		}
		if id, err := set.DeviceInstanceID(d); err == nil && strings.EqualFold(id, instanceID) {
			return set.CallClassInstaller(windows.DIF_REMOVE, d)
		}
	}
}

// WriteComDB réécrit la valeur ComDB.
func (WinOps) WriteComDB(bitmap []byte) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, comDBKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetBinaryValue("ComDB", bitmap)
}

type restorePointInfo struct {
	EventType      uint32
	RestorePtType  uint32
	SequenceNumber int64
	Description    [256]uint16
}

type stateMgrStatus struct {
	Status         uint32
	SequenceNumber int64
}

// CreateRestorePoint crée un point de restauration système (si la
// protection du système est active).
func (WinOps) CreateRestorePoint(desc string) error {
	proc := windows.NewLazySystemDLL("srclient.dll").NewProc("SRSetRestorePointW")
	if err := proc.Find(); err != nil {
		return err
	}
	var ri restorePointInfo
	ri.EventType = 100    // BEGIN_SYSTEM_CHANGE
	ri.RestorePtType = 12 // MODIFY_SETTINGS
	copy(ri.Description[:255], windows.StringToUTF16(desc))
	var st stateMgrStatus
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&ri)), uintptr(unsafe.Pointer(&st)))
	if r == 0 {
		return windows.Errno(st.Status)
	}
	ri.EventType = 101 // END_SYSTEM_CHANGE
	ri.SequenceNumber = st.SequenceNumber
	_, _, _ = proc.Call(uintptr(unsafe.Pointer(&ri)), uintptr(unsafe.Pointer(&st)))
	return nil
}
