//go:build windows

package usb

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"suites/casse/trame/internal/usbids"
	"suites/shared/winapi"
)

// IOCTL (usbioctl.h) : CTL_CODE(FILE_DEVICE_USB, fonction, METHOD_BUFFERED, FILE_ANY_ACCESS).
func usbIOCTL(fn uint32) uint32 { return 0x22<<16 | fn<<2 }

var (
	ioctlGetRootHubName       = usbIOCTL(258)
	ioctlGetHCDDriverKey      = usbIOCTL(265)
	ioctlGetNodeInformation   = usbIOCTL(258)
	ioctlGetDescriptor        = usbIOCTL(260)
	ioctlGetConnectionName    = usbIOCTL(261)
	ioctlGetConnDriverKey     = usbIOCTL(264)
	ioctlGetConnInfoEx        = usbIOCTL(274)
	ioctlGetHubInfoEx         = usbIOCTL(277)
	ioctlGetPortConnectorProp = usbIOCTL(278)
	ioctlGetConnInfoExV2      = usbIOCTL(279)
)

var (
	guidHostController = windows.GUID{Data1: 0x3ABF6F2D, Data2: 0x71C4, Data3: 0x462A, Data4: [8]byte{0x8A, 0x92, 0x1E, 0x68, 0x61, 0xE6, 0xAF, 0x27}}
	cfgmgr32           = windows.NewLazySystemDLL("cfgmgr32.dll")
	procCMGetParent    = cfgmgr32.NewProc("CM_Get_Parent")
	procCMGetChild     = cfgmgr32.NewProc("CM_Get_Child")
	procCMGetSibling   = cfgmgr32.NewProc("CM_Get_Sibling")
	procCMGetDeviceID  = cfgmgr32.NewProc("CM_Get_Device_IDW")
)

func openDevice(path string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(p, windows.GENERIC_WRITE, windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}

func ioctl(h windows.Handle, code uint32, in []byte, outSize int) ([]byte, error) {
	out := make([]byte, outSize)
	var n uint32
	var inPtr *byte
	if len(in) > 0 {
		inPtr = &in[0]
	}
	err := windows.DeviceIoControl(h, code, inPtr, uint32(len(in)), &out[0], uint32(len(out)), &n, nil)
	if err != nil {
		return nil, err
	}
	return out[:n], nil
}

func u32(b []byte, off int) uint32 {
	if off+4 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint32(b[off:])
}

func wstr(b []byte) string { return winapi.UTF16BytesToString(b) }

// nameIOCTL lit une structure {ConnectionIndex?, ActualLength, WCHAR[]}.
func nameIOCTL(h windows.Handle, code uint32, port int) string {
	var in []byte
	off := 4
	if port > 0 {
		in = make([]byte, 8)
		binary.LittleEndian.PutUint32(in, uint32(port))
		off = 8
	} else {
		in = make([]byte, 4)
	}
	out, err := ioctl(h, code, in, 1024)
	if err != nil || len(out) <= off {
		return ""
	}
	return wstr(out[off:])
}

type devInfo struct {
	InstanceID, Name, Service, Class string
	DevInst                          uint32
	Problem, Status                  uint32
	DriverVer, DriverDate, Provider  string
	PortName                         string
}

// collectDevNodes indexe tous les périphériques présents par clé de pilote.
func collectDevNodes() (map[string]*devInfo, map[string]*devInfo) {
	byKey, byID := map[string]*devInfo{}, map[string]*devInfo{}
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return byKey, byID
	}
	defer set.Close()
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			break
		}
		di := &devInfo{DevInst: uint32(d.DevInst)}
		di.InstanceID, _ = set.DeviceInstanceID(d)
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_FRIENDLYNAME); err == nil {
			di.Name, _ = v.(string)
		}
		if di.Name == "" {
			if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_DEVICEDESC); err == nil {
				di.Name, _ = v.(string)
			}
		}
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_SERVICE); err == nil {
			di.Service, _ = v.(string)
		}
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_CLASS); err == nil {
			di.Class, _ = v.(string)
		}
		_ = windows.CM_Get_DevNode_Status(&di.Status, &di.Problem, d.DevInst, 0)
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_DRIVER); err == nil {
			if key, ok := v.(string); ok && key != "" {
				byKey[strings.ToLower(key)] = di
				if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Class\`+key, registry.QUERY_VALUE); err == nil {
					di.DriverVer, _, _ = k.GetStringValue("DriverVersion")
					di.DriverDate, _, _ = k.GetStringValue("DriverDate")
					di.Provider, _, _ = k.GetStringValue("ProviderName")
					k.Close()
				}
			}
		}
		if strings.EqualFold(di.Class, "Ports") {
			if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Enum\`+di.InstanceID+`\Device Parameters`, registry.QUERY_VALUE); err == nil {
				di.PortName, _, _ = k.GetStringValue("PortName")
				k.Close()
			}
		}
		byID[strings.ToUpper(di.InstanceID)] = di
	}
	return byKey, byID
}

func deviceID(inst uint32) string {
	buf := make([]uint16, 512)
	r, _, _ := procCMGetDeviceID.Call(uintptr(inst), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// childCOM cherche un port COM chez le périphérique ou ses descendants
// directs (FTDI : FTDIBUS\… sous le périphérique USB).
func childCOM(di *devInfo, byID map[string]*devInfo) string {
	if di.PortName != "" {
		return di.PortName
	}
	var child uint32
	if r, _, _ := procCMGetChild.Call(uintptr(unsafe.Pointer(&child)), uintptr(di.DevInst), 0); r != 0 {
		return ""
	}
	for i := 0; i < 16 && child != 0; i++ {
		if c := byID[strings.ToUpper(deviceID(child))]; c != nil {
			if c.PortName != "" {
				return c.PortName
			}
			if p := childCOM(c, byID); p != "" {
				return p
			}
		}
		var next uint32
		if r, _, _ := procCMGetSibling.Call(uintptr(unsafe.Pointer(&next)), uintptr(child), 0); r != 0 {
			break
		}
		child = next
	}
	return ""
}

// Enumerate lit l'arbre USB complet du poste.
func Enumerate() *Tree {
	t := &Tree{CollectedAt: time.Now().UTC(), Errors: map[string]string{}, Elevated: winapi.IsElevated()}
	ids := usbids.Load()
	byKey, byID := collectDevNodes()
	paths, err := windows.CM_Get_Device_Interface_List("", &guidHostController, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		t.Errors["controllers"] = err.Error()
	}
	for ci, p := range paths {
		h, err := openDevice(p)
		if err != nil {
			t.Errors[p] = err.Error()
			continue
		}
		ctrl := &Node{Kind: "controller", Path: fmt.Sprint(ci + 1)}
		if key := nameIOCTL(h, ioctlGetHCDDriverKey, 0); key != "" {
			if di := byKey[strings.ToLower(key)]; di != nil {
				fill(ctrl, di)
			}
		}
		root := nameIOCTL(h, ioctlGetRootHubName, 0)
		windows.CloseHandle(h)
		if root != "" {
			rh := &Node{Kind: "roothub", Name: "Root hub", Depth: 1}
			enumerateHub(rh, `\\.\`+root, fmt.Sprint(ci+1), 1, byKey, byID, ids, t)
			if rh.Hub != nil {
				rh.Hub.Root = true
			}
			ctrl.Children = append(ctrl.Children, rh)
		}
		t.Controllers = append(t.Controllers, ctrl)
	}
	readPowerSettings(t)
	return t
}

func fill(n *Node, di *devInfo) {
	n.InstanceID, n.Service, n.Problem = di.InstanceID, di.Service, di.Problem
	n.DriverVer, n.DriverDate, n.DriverProv = di.DriverVer, di.DriverDate, di.Provider
	if di.Name != "" {
		n.Name = di.Name
	}
}

func enumerateHub(hub *Node, path, prefix string, depth int, byKey, byID map[string]*devInfo, ids *usbids.DB, t *Tree) {
	h, err := openDevice(path)
	if err != nil {
		t.Errors[path] = err.Error()
		return
	}
	defer windows.CloseHandle(h)
	ports := 0
	info := &HubInfo{}
	if out, err := ioctl(h, ioctlGetNodeInformation, make([]byte, 76), 76); err == nil && len(out) >= 76 {
		ports = int(out[6])
		info.SelfPowered = out[75] == 0
	}
	if out, err := ioctl(h, ioctlGetHubInfoEx, nil, 128); err == nil && len(out) >= 6 {
		info.USB3 = u32(out, 0) == 3
		if hp := int(binary.LittleEndian.Uint16(out[4:])); hp > 0 {
			ports = hp
		}
	}
	info.Ports = ports
	hub.Hub = info
	for port := 1; port <= ports; port++ {
		n := &Node{Kind: "port", Port: port, Path: prefix + "-" + fmt.Sprint(port), Depth: depth + 1, Speed: SpeedUnknown}
		if depth > 1 {
			n.Path = prefix + "." + fmt.Sprint(port)
		}
		in := make([]byte, 35+30*11)
		binary.LittleEndian.PutUint32(in, uint32(port))
		out, err := ioctl(h, ioctlGetConnInfoEx, in, len(in))
		if err != nil || len(out) < 35 {
			continue
		}
		n.Connection = u32(out, 31)
		n.Speed = Speed(out[23])
		isHub := out[24] != 0
		// Informations V2 (protocoles du port, SuperSpeed).
		v2 := make([]byte, 16)
		binary.LittleEndian.PutUint32(v2, uint32(port))
		binary.LittleEndian.PutUint32(v2[4:], 16)
		binary.LittleEndian.PutUint32(v2[8:], 0x7)
		if o, err := ioctl(h, ioctlGetConnInfoExV2, v2, 16); err == nil && len(o) >= 16 {
			n.HasV2 = true
			proto, flags := u32(o, 8), u32(o, 12)
			n.PortUSB2, n.PortUSB3 = proto&0x2 != 0, proto&0x4 != 0
			n.SSOperating, n.SSCapable = flags&0x1 != 0, flags&0x2 != 0
			n.SSPOperating, n.SSPCapable = flags&0x4 != 0, flags&0x8 != 0
			if n.SSPOperating {
				n.Speed = SpeedSuperPlus
			} else if n.SSOperating && n.Speed < SpeedSuper {
				n.Speed = SpeedSuper
			}
		}
		pp := make([]byte, 512)
		binary.LittleEndian.PutUint32(pp, uint32(port))
		if o, err := ioctl(h, ioctlGetPortConnectorProp, pp[:18], 512); err == nil && len(o) >= 16 {
			props := u32(o, 8)
			n.PortProps = &PortProps{UserConnectable: props&1 != 0, DebugCapable: props&2 != 0, TypeC: props&8 != 0,
				Companion: int(binary.LittleEndian.Uint16(o[14:]))}
			if len(o) > 18 {
				n.PortProps.CompanionHub = wstr(o[16:])
			}
		}
		if n.Connection == 0 {
			hub.Children = append(hub.Children, n)
			continue
		}
		if dd, err := ParseDeviceDescriptor(out[4:22]); err == nil && n.Connection == 1 {
			n.Device = &dd
			n.Kind = "device"
			n.VendorName = ids.Vendor(dd.VID)
			n.ProductName = ids.Product(dd.VID, dd.PID)
			n.ClassName = ids.Class(dd.Class, dd.SubClass, dd.Protocol)
			if c := readConfig(h, port); c != nil {
				n.Config = c
				if dd.Class == 0 && len(c.Interfaces) > 0 && n.ClassName == "" {
					i := c.Interfaces[0]
					n.ClassName = ids.Class(i.Class, i.SubClass, i.Protocol)
				}
			}
			n.Manufacturer = readString(h, port, dd.IManufacturer)
			n.Product = readString(h, port, dd.IProduct)
			n.Serial = readString(h, port, dd.ISerial)
		}
		if key := nameIOCTL(h, ioctlGetConnDriverKey, port); key != "" {
			if di := byKey[strings.ToLower(key)]; di != nil {
				fill(n, di)
				n.COMPort = childCOM(di, byID)
			}
		}
		if isHub {
			n.Kind = "hub"
			if name := nameIOCTL(h, ioctlGetConnectionName, port); name != "" {
				enumerateHub(n, `\\.\`+name, n.Path, depth+1, byKey, byID, ids, t)
			}
		}
		hub.Children = append(hub.Children, n)
	}
}

func descriptorRequest(h windows.Handle, port int, wValue, wIndex uint16, length int) []byte {
	in := make([]byte, 12+length)
	binary.LittleEndian.PutUint32(in, uint32(port))
	in[4], in[5] = 0x80, 6 // GET_DESCRIPTOR
	binary.LittleEndian.PutUint16(in[6:], wValue)
	binary.LittleEndian.PutUint16(in[8:], wIndex)
	binary.LittleEndian.PutUint16(in[10:], uint16(length))
	out, err := ioctl(h, ioctlGetDescriptor, in, len(in))
	if err != nil || len(out) <= 12 {
		return nil
	}
	return out[12:]
}

func readConfig(h windows.Handle, port int) *ConfigDescriptor {
	b := descriptorRequest(h, port, 2<<8, 0, 9)
	if len(b) < 9 {
		return nil
	}
	total := int(binary.LittleEndian.Uint16(b[2:]))
	if total > 9 && total < 4096 {
		if full := descriptorRequest(h, port, 2<<8, 0, total); len(full) >= 9 {
			b = full
		}
	}
	c, err := ParseConfigDescriptor(b)
	if err != nil {
		return nil
	}
	return &c
}

func readString(h windows.Handle, port int, idx uint8) string {
	if idx == 0 {
		return ""
	}
	return strings.TrimSpace(ParseStringDescriptor(descriptorRequest(h, port, 3<<8|uint16(idx), 0x0409, 255)))
}

// --- alimentation : suspension sélective et puissance de charge ---

var (
	powrprof                  = windows.NewLazySystemDLL("powrprof.dll")
	procPowerGetActiveScheme  = powrprof.NewProc("PowerGetActiveScheme")
	procPowerReadACValueIndex = powrprof.NewProc("PowerReadACValueIndex")
	procPowerReadDCValueIndex = powrprof.NewProc("PowerReadDCValueIndex")
	guidSubUSB                = windows.GUID{Data1: 0x2a737441, Data2: 0x1930, Data3: 0x4402, Data4: [8]byte{0x8d, 0x77, 0xb2, 0xbe, 0xbb, 0xa3, 0x08, 0xa3}}
	guidSelectiveSuspend      = windows.GUID{Data1: 0x48e6b7a6, Data2: 0x50f5, Data3: 0x4782, Data4: [8]byte{0xa5, 0xd4, 0x53, 0xbb, 0x8f, 0x07, 0xe2, 0x26}}
	guidBattery               = windows.GUID{Data1: 0x72631e54, Data2: 0x78a4, Data3: 0x11d0, Data4: [8]byte{0xbc, 0xf7, 0x00, 0xaa, 0x00, 0xb7, 0xb3, 0x2a}}
)

func readPowerSettings(t *Tree) {
	var scheme *windows.GUID
	if r, _, _ := procPowerGetActiveScheme.Call(0, uintptr(unsafe.Pointer(&scheme))); r == 0 && scheme != nil {
		var ac, dc uint32
		if r, _, _ := procPowerReadACValueIndex.Call(0, uintptr(unsafe.Pointer(scheme)), uintptr(unsafe.Pointer(&guidSubUSB)), uintptr(unsafe.Pointer(&guidSelectiveSuspend)), uintptr(unsafe.Pointer(&ac))); r == 0 {
			b := ac == 1
			t.SelectiveSusp = &b
		}
		if r, _, _ := procPowerReadDCValueIndex.Call(0, uintptr(unsafe.Pointer(scheme)), uintptr(unsafe.Pointer(&guidSubUSB)), uintptr(unsafe.Pointer(&guidSelectiveSuspend)), uintptr(unsafe.Pointer(&dc))); r == 0 {
			b := dc == 1
			t.SelectiveDC = &b
		}
		_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(scheme)))
	}
	if rate, ok := batteryChargeRate(); ok {
		t.ChargeRateMW = &rate
	}
}

func batteryChargeRate() (int, bool) {
	paths, err := windows.CM_Get_Device_Interface_List("", &guidBattery, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil || len(paths) == 0 {
		return 0, false
	}
	p, _ := windows.UTF16PtrFromString(paths[0])
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(h)
	wait := make([]byte, 4)
	tag, err := ioctl(h, 0x294040, wait, 4) // IOCTL_BATTERY_QUERY_TAG
	if err != nil || len(tag) < 4 || u32(tag, 0) == 0 {
		return 0, false
	}
	in := make([]byte, 20) // BATTERY_WAIT_STATUS
	copy(in, tag[:4])
	st, err := ioctl(h, 0x29404C, in, 16) // IOCTL_BATTERY_QUERY_STATUS
	if err != nil || len(st) < 16 {
		return 0, false
	}
	const charging = 0x4
	rate := int(int32(u32(st, 12)))
	if u32(st, 0)&charging == 0 || rate <= 0 {
		return 0, false
	}
	return rate, true
}
