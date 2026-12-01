package usb

import "time"

// Speed est la vitesse négociée (USB_DEVICE_SPEED étendu).
type Speed int

// Vitesses.
const (
	SpeedLow Speed = iota
	SpeedFull
	SpeedHigh
	SpeedSuper
	SpeedSuperPlus
	SpeedUnknown Speed = -1
)

// String rend la vitesse lisible.
func (s Speed) String() string {
	switch s {
	case SpeedLow:
		return "USB 1.1 Low Speed (1,5 Mb/s)"
	case SpeedFull:
		return "USB 1.1 Full Speed (12 Mb/s)"
	case SpeedHigh:
		return "USB 2.0 High Speed (480 Mb/s)"
	case SpeedSuper:
		return "USB 3 SuperSpeed (5 Gb/s)"
	case SpeedSuperPlus:
		return "USB 3 SuperSpeed+ (10/20 Gb/s)"
	}
	return "?"
}

// Statuts de connexion (USB_CONNECTION_STATUS).
var ConnectionStatus = map[uint32]string{0: "noDevice", 1: "connected", 2: "failedEnumeration", 3: "generalFailure",
	4: "overcurrent", 5: "notEnoughPower", 6: "notEnoughBandwidth", 7: "hubNestedTooDeeply", 8: "inLegacyHub", 9: "enumerating", 10: "reset"}

// PortProps décrit le connecteur physique (USB_PORT_CONNECTOR_PROPERTIES).
type PortProps struct {
	UserConnectable bool   `json:"user_connectable"`
	DebugCapable    bool   `json:"debug_capable"`
	TypeC           bool   `json:"type_c"`
	Companion       int    `json:"companion_port,omitempty"`
	CompanionHub    string `json:"companion_hub,omitempty"`
}

// HubInfo décrit un hub.
type HubInfo struct {
	Ports       int  `json:"ports"`
	SelfPowered bool `json:"self_powered"`
	USB3        bool `json:"usb3"`
	Root        bool `json:"root"`
}

// Node est un nœud de l'arbre.
type Node struct {
	Kind         string            `json:"kind"` // controller, roothub, hub, device, port
	Name         string            `json:"name"`
	Port         int               `json:"port,omitempty"`
	Path         string            `json:"path,omitempty"`
	InstanceID   string            `json:"instance_id,omitempty"`
	DriverKey    string            `json:"driver_key,omitempty"`
	Service      string            `json:"service,omitempty"`
	DriverVer    string            `json:"driver_version,omitempty"`
	DriverDate   string            `json:"driver_date,omitempty"`
	DriverProv   string            `json:"driver_provider,omitempty"`
	Problem      uint32            `json:"problem,omitempty"`
	Connection   uint32            `json:"connection_status"`
	Speed        Speed             `json:"speed"`
	PortUSB2     bool              `json:"port_usb2"` // protocoles supportés par le port (V2)
	PortUSB3     bool              `json:"port_usb3"`
	PortUSB4     bool              `json:"port_usb4,omitempty"`
	SSCapable    bool              `json:"superspeed_capable"`
	SSOperating  bool              `json:"superspeed_operating"`
	SSPCapable   bool              `json:"superspeedplus_capable"`
	SSPOperating bool              `json:"superspeedplus_operating"`
	HasV2        bool              `json:"has_v2"` // informations V2 disponibles (Windows 8+)
	Device       *DeviceDescriptor `json:"device,omitempty"`
	Config       *ConfigDescriptor `json:"config,omitempty"`
	Manufacturer string            `json:"manufacturer,omitempty"`
	Product      string            `json:"product,omitempty"`
	Serial       string            `json:"serial,omitempty"`
	VendorName   string            `json:"vendor_name,omitempty"` // base usb.ids
	ProductName  string            `json:"product_name,omitempty"`
	ClassName    string            `json:"class_name,omitempty"`
	Hub          *HubInfo          `json:"hub,omitempty"`
	PortProps    *PortProps        `json:"port_props,omitempty"`
	Depth        int               `json:"depth"`
	Children     []*Node           `json:"children,omitempty"`
	// COM : port série associé (puces série).
	COMPort string `json:"com_port,omitempty"`
}

// Tree est l'arbre complet.
type Tree struct {
	CollectedAt   time.Time         `json:"collected_at"`
	Controllers   []*Node           `json:"controllers"`
	Errors        map[string]string `json:"errors,omitempty"`
	SelectiveSusp *bool             `json:"selective_suspend_ac,omitempty"` // plan d'alimentation actif (secteur)
	SelectiveDC   *bool             `json:"selective_suspend_dc,omitempty"` // sur batterie
	ChargeRateMW  *int              `json:"charge_rate_mw,omitempty"`       // batterie : puissance de charge (« au mieux »)
	Elevated      bool              `json:"elevated"`
}

// Walk parcourt l'arbre en profondeur (parent fourni).
func (t *Tree) Walk(fn func(n, parent *Node)) {
	var rec func(n, p *Node)
	rec = func(n, p *Node) {
		fn(n, p)
		for _, c := range n.Children {
			rec(c, n)
		}
	}
	for _, c := range t.Controllers {
		rec(c, nil)
	}
}

// Devices liste les périphériques (hors contrôleurs et ports vides).
func (t *Tree) Devices() []*Node {
	var out []*Node
	t.Walk(func(n, _ *Node) {
		if n.Kind == "device" || n.Kind == "hub" {
			out = append(out, n)
		}
	})
	return out
}

// Label rend un libellé lisible d'un périphérique.
func (n *Node) Label() string {
	for _, s := range []string{n.Name, n.Product, n.ProductName} {
		if s != "" {
			return s
		}
	}
	if n.Device != nil {
		return VIDPID(n.Device.VID, n.Device.PID)
	}
	return n.Kind
}

// VIDPID formate « VID_0403&PID_6001 ».
func VIDPID(v, p uint16) string { return fmtHex4("VID_", v) + "&" + fmtHex4("PID_", p) }

func fmtHex4(prefix string, v uint16) string {
	const h = "0123456789ABCDEF"
	return prefix + string([]byte{h[v>>12&0xf], h[v>>8&0xf], h[v>>4&0xf], h[v&0xf]})
}
