//go:build windows

package display

import (
	"context"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/maxb1906/socle/v2/winutil"
)

// CollectRoom lit les périphériques USB présents, la présence d'un
// contrôleur USB4/Thunderbolt, les sorties audio actives et la prise en
// charge de Miracast. Lecture seule.
func CollectRoom() Room {
	var r Room
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		r.RoomErrors = append(r.RoomErrors, "setupapi: "+err.Error())
	} else {
		for i := 0; ; i++ {
			d, err := set.EnumDeviceInfo(i)
			if err != nil {
				break
			}
			inst, _ := set.DeviceInstanceID(d)
			up := strings.ToUpper(inst)
			if strings.HasPrefix(up, `USB4\`) || strings.HasPrefix(up, `THUNDERBOLT\`) {
				r.USB4 = true
			}
			if svc, err := set.DeviceRegistryProperty(d, windows.SPDRP_SERVICE); err == nil {
				if s, ok := svc.(string); ok && (strings.EqualFold(s, "Usb4HostRouter") || strings.EqualFold(s, "ThunderboltService")) {
					r.USB4 = true
				}
			}
			if vid, pid, ok := ParseUSBID(inst); ok {
				dev := USBDevice{VID: vid, PID: pid, InstanceID: inst}
				if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_DEVICEDESC); err == nil {
					dev.Name, _ = v.(string)
				}
				if vid == VIDDisplayLink || vid == VIDPulseEight {
					r.USB = append(r.USB, dev)
				}
			}
		}
		_ = set.Close()
	}
	r.AudioOut = AudioOutputs(winutil.SystemRegistry())
	if out, err := (winutil.ExecRunner{}).Run(context.Background(), 10*time.Second, "netsh", "wlan", "show", "drivers"); err == nil {
		r.Miracast = ParseMiracast(string(out.Stdout))
	}
	return r
}
