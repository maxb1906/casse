//go:build windows

package monitor

import (
	"time"

	"golang.org/x/sys/windows"

	"github.com/maxb1906/casse/pkg/eventlog"
)

// USBDevices liste les périphériques présents de l'énumérateur USB.
func USBDevices() ([]Dev, error) {
	set, err := windows.SetupDiGetClassDevsEx(nil, "USB", 0, windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, 0, "")
	if err != nil {
		return nil, err
	}
	defer set.Close()
	var out []Dev
	for i := 0; ; i++ {
		d, err := set.EnumDeviceInfo(i)
		if err != nil {
			break
		}
		dv := Dev{}
		dv.InstanceID, _ = set.DeviceInstanceID(d)
		if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_FRIENDLYNAME); err == nil {
			dv.Name, _ = v.(string)
		}
		if dv.Name == "" {
			if v, err := set.DeviceRegistryProperty(d, windows.SPDRP_DEVICEDESC); err == nil {
				dv.Name, _ = v.(string)
			}
		}
		out = append(out, dv)
	}
	return out, nil
}

// History lit l'historique Kernel-PnP (périphériques configurés, démarrés,
// supprimés) des dernières heures.
func History(since time.Duration) ([]eventlog.Event, error) {
	return eventlog.New().Read(eventlog.Query{Channel: "Microsoft-Windows-Kernel-PnP/Configuration",
		XPath: eventlog.BuildXPath("", []int{400, 410, 420, 430}, since), Max: 300})
}
