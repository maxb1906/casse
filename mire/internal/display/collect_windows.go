//go:build windows

package display

import (
	"encoding/binary"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/maxb1906/casse/mire/internal/edid"
	"github.com/maxb1906/casse/pkg/winapi"
)

var (
	user32                           = windows.NewLazySystemDLL("user32.dll")
	procGetDisplayConfigBufferSizes  = user32.NewProc("GetDisplayConfigBufferSizes")
	procQueryDisplayConfig           = user32.NewProc("QueryDisplayConfig")
	procDisplayConfigGetDeviceInfo   = user32.NewProc("DisplayConfigGetDeviceInfo")
	procEnumDisplayMonitors          = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	procSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	procEnumWindows                  = user32.NewProc("EnumWindows")
	procIsWindowVisible              = user32.NewProc("IsWindowVisible")
	procGetWindowTextLengthW         = user32.NewProc("GetWindowTextLengthW")
	procGetWindowThreadProcessID     = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowDpiAwarenessContext = user32.NewProc("GetWindowDpiAwarenessContext")
	procGetAwarenessFromDpiAwareness = user32.NewProc("GetAwarenessFromDpiAwarenessContext")
	procAreDpiAwarenessContextsEqual = user32.NewProc("AreDpiAwarenessContextsEqual")
	procGetDpiForMonitor             = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")
	guidDisplayClass                 = windows.GUID{Data1: 0x4d36e968, Data2: 0xe325, Data3: 0x11ce, Data4: [8]byte{0xbf, 0xc1, 0x08, 0x00, 0x2b, 0xe1, 0x03, 0x18}}
)

const (
	qdcOnlyActivePaths     = 0x2
	modeInfoSource         = 1
	modeInfoTarget         = 2
	pathSize               = 72
	modeSize               = 64
	infoGetSourceName      = 1
	infoGetTargetName      = 2
	infoGetAdvancedColor   = 9
	infoGetSDRWhiteLevel   = 11
	dpiContextPerMonitorV2 = ^uintptr(3) // -4
)

func le32(b []byte, o int) uint32 { return binary.LittleEndian.Uint32(b[o:]) }

func deviceInfo(typ uint32, size int, luid []byte, id uint32) []byte {
	b := make([]byte, size)
	binary.LittleEndian.PutUint32(b[0:], typ)
	binary.LittleEndian.PutUint32(b[4:], uint32(size))
	copy(b[8:16], luid)
	binary.LittleEndian.PutUint32(b[16:], id)
	r, _, _ := procDisplayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&b[0])))
	if r != 0 {
		return nil
	}
	return b
}

func wchars(b []byte) string { return winapi.UTF16BytesToString(b) }

type monInfo struct {
	h      uintptr
	device string
}

func monitors() []monInfo {
	var out []monInfo
	cb := syscall.NewCallback(func(h, hdc, rect, lp uintptr) uintptr {
		mi := make([]byte, 104)
		binary.LittleEndian.PutUint32(mi, 104)
		if r, _, _ := procGetMonitorInfoW.Call(h, uintptr(unsafe.Pointer(&mi[0]))); r != 0 {
			out = append(out, monInfo{h: h, device: wchars(mi[40:104])})
		}
		return 1
	})
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, cb, 0)
	return out
}

// Collect lit la configuration d'affichage.
func Collect() *State {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if procSetThreadDpiAwarenessContext.Find() == nil {
		_, _, _ = procSetThreadDpiAwarenessContext.Call(dpiContextPerMonitorV2)
	}
	s := &State{CollectedAt: time.Now().UTC(), Errors: map[string]string{}, Elevated: winapi.IsElevated()}
	s.Adapters = adapters()
	var np, nm uint32
	if r, _, _ := procGetDisplayConfigBufferSizes.Call(qdcOnlyActivePaths, uintptr(unsafe.Pointer(&np)), uintptr(unsafe.Pointer(&nm))); r != 0 {
		s.Errors["displayconfig"] = windows.Errno(r).Error()
		return s
	}
	paths := make([]byte, int(np)*pathSize+8)
	modes := make([]byte, int(nm)*modeSize+8)
	if r, _, _ := procQueryDisplayConfig.Call(qdcOnlyActivePaths, uintptr(unsafe.Pointer(&np)), uintptr(unsafe.Pointer(&paths[0])),
		uintptr(unsafe.Pointer(&nm)), uintptr(unsafe.Pointer(&modes[0])), 0); r != 0 {
		s.Errors["displayconfig"] = windows.Errno(r).Error()
		return s
	}
	mons := monitors()
	for i := 0; i < int(np); i++ {
		p := paths[i*pathSize : (i+1)*pathSize]
		srcLUID, srcID, srcMode := p[0:8], le32(p, 8), le32(p, 12)
		tgtLUID, tgtID, tgtMode := p[20:28], le32(p, 28), le32(p, 32)
		m := Monitor{Connector: ConnectorName(le32(p, 36)), Rotation: map[uint32]int{1: 0, 2: 90, 3: 180, 4: 270}[le32(p, 40)]}
		num, den := le32(p, 48), le32(p, 52)
		if den != 0 {
			m.Refresh = float64(num) / float64(den)
		}
		m.Interlaced = le32(p, 56) == 2 || le32(p, 56) == 3
		if srcMode != 0xFFFFFFFF && int(srcMode) < int(nm) {
			mo := modes[int(srcMode)*modeSize:]
			if le32(mo, 0) == modeInfoSource {
				m.Width, m.Height = int(le32(mo, 16)), int(le32(mo, 20))
				m.PosX, m.PosY = int(int32(le32(mo, 28))), int(int32(le32(mo, 32)))
				m.Primary = m.PosX == 0 && m.PosY == 0
			}
		}
		if tgtMode != 0xFFFFFFFF && int(tgtMode) < int(nm) {
			mo := modes[int(tgtMode)*modeSize:]
			if le32(mo, 0) == modeInfoTarget {
				m.TargetW, m.TargetH = int(le32(mo, 40)), int(le32(mo, 44))
				if n, d := le32(mo, 32), le32(mo, 36); d != 0 && m.Refresh == 0 {
					m.Refresh = float64(n) / float64(d)
				}
			}
		}
		if b := deviceInfo(infoGetSourceName, 84, srcLUID, srcID); b != nil {
			m.GDIName = wchars(b[20:84])
		}
		if b := deviceInfo(infoGetTargetName, 420, tgtLUID, tgtID); b != nil {
			m.FriendlyName = wchars(b[36:164])
			m.DevicePath = wchars(b[164:420])
			if c := ConnectorName(le32(b, 24)); c != "other" {
				m.Connector = c
			}
		}
		if b := deviceInfo(infoGetAdvancedColor, 32, tgtLUID, tgtID); b != nil {
			v := le32(b, 20)
			m.HDRSupported, m.HDREnabled = v&1 != 0, v&2 != 0
			m.ColorEncoding = map[uint32]string{0: "rgb", 1: "ycbcr444", 2: "ycbcr422", 3: "ycbcr420", 4: "intensity"}[le32(b, 24)]
			m.BitsPerColor = int(le32(b, 28))
		}
		if b := deviceInfo(infoGetSDRWhiteLevel, 24, tgtLUID, tgtID); b != nil {
			m.SDRWhiteNits = float64(le32(b, 20)) * 80 / 1000
		}
		for _, mi := range mons {
			if strings.EqualFold(mi.device, m.GDIName) {
				var x, y uint32
				if r, _, _ := procGetDpiForMonitor.Call(mi.h, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); r == 0 {
					m.DPI = int(x)
					m.Scale = int(x) * 100 / 96
				}
				m.HDCP = queryHDCP(mi.h)
			}
		}
		m.InstanceID = instanceFromPath(m.DevicePath)
		if strings.Contains(strings.ToLower(m.InstanceID), "displaylink") || adapterIsDisplayLink(s.Adapters, m) {
			m.Connector = "displaylink"
		}
		if m.InstanceID != "" {
			if raw, err := readEDID(m.InstanceID); err != nil {
				m.EDIDError = err.Error()
			} else if e, err := edid.Parse(raw); err != nil {
				m.EDIDError = err.Error()
			} else {
				m.EDID = e
			}
		}
		s.Monitors = append(s.Monitors, m)
	}
	s.Apps = appsDPI()
	return s
}

// instanceFromPath : « \\?\DISPLAY#GSM5B9A#5&1a&0&UID4352#{…} » → « DISPLAY\GSM5B9A\5&1a&0&UID4352 ».
func instanceFromPath(p string) string {
	p = strings.TrimPrefix(p, `\\?\`)
	if i := strings.Index(p, "#{"); i >= 0 {
		p = p[:i]
	}
	return strings.ReplaceAll(p, "#", `\`)
}

func readEDID(inst string) ([]byte, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Enum\`+inst+`\Device Parameters`, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	b, _, err := k.GetBinaryValue("EDID")
	return b, err
}

func adapters() []Adapter {
	var out []Adapter
	set, err := windows.SetupDiGetClassDevsEx(&guidDisplayClass, "", 0, windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return out
	}
	defer set.Close()
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			break
		}
		a := Adapter{}
		a.InstanceID, _ = set.DeviceInstanceID(d)
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_DEVICEDESC); err == nil {
			a.Name, _ = v.(string)
		}
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_SERVICE); err == nil {
			a.Service, _ = v.(string)
		}
		var st uint32
		_ = windows.CM_Get_DevNode_Status(&st, &a.Problem, d.DevInst, 0)
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_DRIVER); err == nil {
			if key, ok := v.(string); ok {
				if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Class\`+key, registry.QUERY_VALUE); err == nil {
					a.DriverVer, _, _ = k.GetStringValue("DriverVersion")
					a.DriverDate, _, _ = k.GetStringValue("DriverDate")
					a.Provider, _, _ = k.GetStringValue("ProviderName")
					k.Close()
				}
			}
		}
		svc := strings.ToLower(a.Service)
		a.Basic = svc == "basicdisplay" || svc == "basicrender"
		a.DisplayLink = strings.Contains(strings.ToLower(a.Provider+" "+a.Name), "displaylink")
		out = append(out, a)
	}
	return out
}

func adapterIsDisplayLink(as []Adapter, m Monitor) bool {
	if m.Connector != "indirect-wired" && m.Connector != "other" {
		return false
	}
	for _, a := range as {
		if a.DisplayLink {
			return true
		}
	}
	return false
}

func appsDPI() []AppDPI {
	if procGetWindowDpiAwarenessContext.Find() != nil {
		return nil
	}
	seen := map[uint32]bool{}
	var out []AppDPI
	cb := syscall.NewCallback(func(h, lp uintptr) uintptr {
		if v, _, _ := procIsWindowVisible.Call(h); v == 0 {
			return 1
		}
		if n, _, _ := procGetWindowTextLengthW.Call(h); n == 0 {
			return 1
		}
		var pid uint32
		_, _, _ = procGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if seen[pid] || pid == windows.GetCurrentProcessId() {
			return 1
		}
		seen[pid] = true
		ctx, _, _ := procGetWindowDpiAwarenessContext.Call(h)
		aw, _, _ := procGetAwarenessFromDpiAwareness.Call(ctx)
		name := map[uintptr]string{0: "unaware", 1: "system", 2: "per-monitor"}[aw]
		if eq, _, _ := procAreDpiAwarenessContextsEqual.Call(ctx, dpiContextPerMonitorV2); eq != 0 {
			name = "per-monitor-v2"
		}
		if eq, _, _ := procAreDpiAwarenessContextsEqual.Call(ctx, ^uintptr(4)); eq != 0 { // -5 : unaware GDI scaled
			name = "unaware-gdi-scaled"
		}
		out = append(out, AppDPI{PID: pid, Name: processName(pid), Awareness: name})
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
	return out
}

func processName(pid uint32) string {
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
	return filepath.Base(windows.UTF16ToString(buf[:n]))
}
