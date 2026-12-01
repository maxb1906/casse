// Package usb modélise l'arbre USB (contrôleurs, hubs, ports, périphériques)
// et en tire les diagnostics de Trame. Le décodage des descripteurs et
// l'analyse sont en pur Go ; l'énumération Windows est dans enum_windows.go.
package usb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf16"
)

// DeviceDescriptor est le descripteur de périphérique (USB 2.0 §9.6.1).
type DeviceDescriptor struct {
	BcdUSB        uint16 `json:"bcd_usb"`
	Class         uint8  `json:"class"`
	SubClass      uint8  `json:"subclass"`
	Protocol      uint8  `json:"protocol"`
	MaxPacket0    uint8  `json:"max_packet0"`
	VID           uint16 `json:"vid"`
	PID           uint16 `json:"pid"`
	BcdDevice     uint16 `json:"bcd_device"`
	IManufacturer uint8  `json:"i_manufacturer"`
	IProduct      uint8  `json:"i_product"`
	ISerial       uint8  `json:"i_serial"`
	NumConfigs    uint8  `json:"num_configs"`
}

// ParseDeviceDescriptor décode 18 octets.
func ParseDeviceDescriptor(b []byte) (DeviceDescriptor, error) {
	if len(b) < 18 || b[0] < 18 || b[1] != 1 {
		return DeviceDescriptor{}, errors.New("descripteur de périphérique invalide")
	}
	le := binary.LittleEndian
	return DeviceDescriptor{BcdUSB: le.Uint16(b[2:]), Class: b[4], SubClass: b[5], Protocol: b[6], MaxPacket0: b[7],
		VID: le.Uint16(b[8:]), PID: le.Uint16(b[10:]), BcdDevice: le.Uint16(b[12:]), IManufacturer: b[14], IProduct: b[15],
		ISerial: b[16], NumConfigs: b[17]}, nil
}

// USBVersion rend bcdUSB lisible (« 3.2 »).
func (d DeviceDescriptor) USBVersion() string { return BCD(d.BcdUSB) }

// BCD rend un nombre BCD « 0x0210 » en « 2.10 » (sans zéros inutiles).
func BCD(v uint16) string {
	maj := (v>>12)*10 + (v>>8)&0xf
	min := (v>>4)&0xf*10 + v&0xf
	if v&0xf == 0 {
		return fmt.Sprintf("%d.%d", maj, (v>>4)&0xf)
	}
	return fmt.Sprintf("%d.%02d", maj, min)
}

// Interface résume un descripteur d'interface.
type Interface struct {
	Number    uint8 `json:"number"`
	Alt       uint8 `json:"alt"`
	Class     uint8 `json:"class"`
	SubClass  uint8 `json:"subclass"`
	Protocol  uint8 `json:"protocol"`
	Endpoints uint8 `json:"endpoints"`
}

// ConfigDescriptor résume un descripteur de configuration et ses interfaces.
type ConfigDescriptor struct {
	TotalLength   uint16      `json:"total_length"`
	NumInterfaces uint8       `json:"num_interfaces"`
	Value         uint8       `json:"value"`
	Attributes    uint8       `json:"attributes"`
	MaxPower      uint8       `json:"max_power_raw"`
	SelfPowered   bool        `json:"self_powered"`
	RemoteWakeup  bool        `json:"remote_wakeup"`
	Interfaces    []Interface `json:"interfaces"`
}

// ParseConfigDescriptor décode le descripteur de configuration complet.
func ParseConfigDescriptor(b []byte) (ConfigDescriptor, error) {
	if len(b) < 9 || b[1] != 2 {
		return ConfigDescriptor{}, errors.New("descripteur de configuration invalide")
	}
	c := ConfigDescriptor{TotalLength: binary.LittleEndian.Uint16(b[2:]), NumInterfaces: b[4], Value: b[5], Attributes: b[7], MaxPower: b[8]}
	c.SelfPowered = c.Attributes&0x40 != 0
	c.RemoteWakeup = c.Attributes&0x20 != 0
	for i := int(b[0]); i+2 <= len(b); {
		l := int(b[i])
		if l < 2 || i+l > len(b) {
			break
		}
		if b[i+1] == 4 && l >= 9 { // INTERFACE
			c.Interfaces = append(c.Interfaces, Interface{Number: b[i+2], Alt: b[i+3], Endpoints: b[i+4], Class: b[i+5], SubClass: b[i+6], Protocol: b[i+7]})
		}
		i += l
	}
	return c, nil
}

// MaxPowerMA renvoie la consommation déclarée en mA (unités 2 mA en
// USB 2, 8 mA en SuperSpeed).
func (c ConfigDescriptor) MaxPowerMA(superSpeed bool) int {
	if superSpeed {
		return int(c.MaxPower) * 8
	}
	return int(c.MaxPower) * 2
}

// ParseStringDescriptor décode un descripteur de chaîne UTF-16LE.
func ParseStringDescriptor(b []byte) string {
	if len(b) < 2 || b[1] != 3 {
		return ""
	}
	n := int(b[0])
	if n > len(b) {
		n = len(b)
	}
	u := make([]uint16, 0, (n-2)/2)
	for i := 2; i+1 < n; i += 2 {
		u = append(u, binary.LittleEndian.Uint16(b[i:]))
	}
	return string(utf16.Decode(u))
}

// HubDescriptor résume le descripteur de hub (USB 2.0 §11.23.2.1).
type HubDescriptor struct {
	Ports           uint8  `json:"ports"`
	Characteristics uint16 `json:"characteristics"`
	PowerOn2GoodMS  int    `json:"power_on_to_good_ms"`
	HubControlMA    int    `json:"hub_control_current_ma"`
}

// ParseHubDescriptor décode un descripteur de hub USB 2 (type 0x29) ou
// SuperSpeed (0x2a).
func ParseHubDescriptor(b []byte) (HubDescriptor, error) {
	if len(b) < 7 || (b[1] != 0x29 && b[1] != 0x2a) {
		return HubDescriptor{}, errors.New("descripteur de hub invalide")
	}
	return HubDescriptor{Ports: b[2], Characteristics: binary.LittleEndian.Uint16(b[3:]), PowerOn2GoodMS: int(b[5]) * 2, HubControlMA: int(b[6])}, nil
}
