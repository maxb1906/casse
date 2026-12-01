package usb

// Chip décrit une puce série USB connue.
type Chip struct {
	Family string `json:"family"`
	Key    string `json:"key"` // clé i18n trame.chip.<key>
}

// SerialChip identifie les convertisseurs USB-série courants.
func SerialChip(vid, pid, bcdDevice uint16) (Chip, bool) {
	switch vid {
	case 0x0403: // FTDI
		switch pid {
		case 0x0000:
			return Chip{"FTDI (contrefaçon neutralisée, PID 0000)", "ftdi.bricked"}, true
		case 0x6001, 0x6010, 0x6011, 0x6014, 0x6015, 0x6048:
			return Chip{"FTDI", "ftdi"}, true
		}
	case 0x067B: // Prolific
		switch pid {
		case 0x2303:
			if bcdDevice == 0x0300 {
				return Chip{"Prolific PL2303HXA/XA (fin de vie 2012)", "pl2303.eol"}, true
			}
			return Chip{"Prolific PL2303", "pl2303"}, true
		case 0x23A3, 0x23B3, 0x23C3, 0x23D3, 0x23E3, 0x23F3:
			return Chip{"Prolific PL2303GC/GS/GT/GL", "pl2303"}, true
		}
	case 0x1A86: // WCH
		switch pid {
		case 0x7523, 0x5523, 0x7522:
			return Chip{"WCH CH340/CH341", "ch340"}, true
		case 0x55D4, 0x55D3, 0x55D2:
			return Chip{"WCH CH9102/CH343", "ch340"}, true
		}
	case 0x10C4: // Silicon Labs
		switch pid {
		case 0xEA60, 0xEA70, 0xEA71, 0xEA80:
			return Chip{"Silicon Labs CP210x", "cp210x"}, true
		}
	}
	return Chip{}, false
}

// Dock signale un périphérique d'accueil ou d'affichage USB.
func Dock(vid uint16, name string) (string, bool) {
	if vid == 0x17E9 {
		return "displaylink", true
	}
	for _, w := range []string{"dock", "Dock", "DOCK", "Thunderbolt", "USB4"} {
		if containsWord(name, w) {
			return "dock", true
		}
	}
	return "", false
}

func containsWord(s, w string) bool {
	for i := 0; i+len(w) <= len(s); i++ {
		if s[i:i+len(w)] == w {
			return true
		}
	}
	return false
}
