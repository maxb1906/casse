package display

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/winutil"
)

// USBDevice est un périphérique USB présent (identifiants VID/PID).
type USBDevice struct {
	VID        string `json:"vid"`
	PID        string `json:"pid"`
	Name       string `json:"name,omitempty"`
	InstanceID string `json:"instance_id"`
}

// Room complète l'état pour les docks et salles de réunion.
type Room struct {
	USB        []USBDevice `json:"usb,omitempty"`
	USB4       bool        `json:"usb4_thunderbolt"` // contrôleur USB4/Thunderbolt présent
	AudioOut   []string    `json:"audio_out,omitempty"`
	Miracast   *Miracast   `json:"miracast,omitempty"`
	RoomErrors []string    `json:"errors,omitempty"`
}

// Miracast : prise en charge de l'affichage sans fil (netsh wlan show drivers).
type Miracast struct {
	Supported bool `json:"supported"`
	Graphics  bool `json:"graphics_driver"`
	WiFi      bool `json:"wifi_driver"`
}

var (
	reUSBID = regexp.MustCompile(`(?i)^USB\\VID_([0-9A-F]{4})&PID_([0-9A-F]{4})`)
	// Ligne « Wireless Display Supported: Yes (Graphics Driver: Yes, Wi-Fi Driver: Yes) » en EN/FR/NL/DE.
	reMiracast = regexp.MustCompile(`(?i)(wireless display supported|affichage sans fil pris en charge|draadloze weergave ondersteund|drahtlose anzeige unterstützt)\s*:\s*(\S+)\s*\((.*)\)`)
	reYes      = regexp.MustCompile(`(?i)^(yes|oui|ja)\b`)
	reProj     = regexp.MustCompile(`(?i)(projector|projecteur|beamer|\bPJ\b|epson|optoma|\bEB-|\bVPL|\bPT-|\bMX\d|\bMW\d|\bMH\d|\bTH\d|\bNP-|\bME\d{3}|casio|vivitek|\bLV-)`)
)

// ParseUSBID extrait VID/PID d'un identifiant d'instance USB.
func ParseUSBID(inst string) (vid, pid string, ok bool) {
	m := reUSBID.FindStringSubmatch(inst)
	if m == nil {
		return "", "", false
	}
	return strings.ToUpper(m[1]), strings.ToUpper(m[2]), true
}

// ParseMiracast décode « netsh wlan show drivers » (premier adaptateur).
func ParseMiracast(out string) *Miracast {
	for _, l := range strings.Split(out, "\n") {
		m := reMiracast.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		mc := &Miracast{Supported: reYes.MatchString(m[2])}
		for _, part := range strings.Split(m[3], ",") {
			k, v, ok := strings.Cut(part, ":")
			if !ok {
				continue
			}
			yes := reYes.MatchString(strings.TrimSpace(v))
			kl := strings.ToLower(k)
			switch {
			case strings.Contains(kl, "wi-fi") || strings.Contains(kl, "wifi") || strings.Contains(kl, "wlan"):
				mc.WiFi = yes
			default:
				mc.Graphics = yes
			}
		}
		return mc
	}
	return nil
}

// Identifiants USB connus.
const (
	VIDDisplayLink = "17E9"
	VIDPulseEight  = "2548"
)

// PulseEight indique si un adaptateur USB-CEC Pulse-Eight est présent.
func (r Room) PulseEight() bool {
	for _, d := range r.USB {
		if d.VID == VIDPulseEight && (d.PID == "1001" || d.PID == "1002") {
			return true
		}
	}
	return false
}

// DisplayLinkUSB indique si un périphérique DisplayLink est branché.
func (r Room) DisplayLinkUSB() bool {
	for _, d := range r.USB {
		if d.VID == VIDDisplayLink {
			return true
		}
	}
	return false
}

// IsProjector : projecteur reconnu par l'EDID (nom, ou taille d'image non
// définie avec une résolution native de vidéoprojecteur).
func (m Monitor) IsProjector() bool {
	e := m.EDID
	if e == nil {
		return false
	}
	if reProj.MatchString(e.Name) {
		return true
	}
	if e.WidthCM == 0 && e.HeightCM == 0 && m.Connector != "internal" && m.Connector != "dp-embedded" {
		if nat, ok := e.Native(); ok {
			switch [2]int{nat.HActive, nat.VActive} {
			case [2]int{1024, 768}, [2]int{1280, 800}, [2]int{1280, 768}, [2]int{1920, 1200}, [2]int{800, 600}:
				return true
			}
		}
	}
	return false
}

// IsTV : téléviseur ou grand écran de salle (≥ 40 pouces) en HDMI.
func (m Monitor) IsTV() bool {
	e := m.EDID
	if e == nil || m.Connector != "hdmi" {
		return false
	}
	for _, d := range e.DisplayID {
		if d.ProductType == 4 { // DisplayID 1.x : récepteur de télévision
			return true
		}
	}
	return math.Hypot(float64(e.WidthCM), float64(e.HeightCM)) >= 100
}

// cloned : écrans en mode dupliqué (même origine et même taille de bureau).
func cloned(s *State, m *Monitor) bool {
	for i := range s.Monitors {
		o := &s.Monitors[i]
		if o != m && o.GDIName != m.GDIName && o.PosX == m.PosX && o.PosY == m.PosY && o.Width == m.Width && o.Height == m.Height {
			return true
		}
	}
	return false
}

// hasAudioFor : une sortie audio active porte le nom de l'écran.
func hasAudioFor(r Room, m *Monitor) bool {
	name := strings.ToLower(m.Label())
	for _, a := range r.AudioOut {
		if name != "" && strings.Contains(strings.ToLower(a), name) {
			return true
		}
	}
	return false
}

// DisplayLinkMaxAge : au-delà, le pilote DisplayLink est jugé ancien.
const DisplayLinkMaxAge = 2 * 365 * 24 * time.Hour

// parseDriverDate lit « 6-21-2024 » (registre Class) ou « 2024-06-21 ».
func parseDriverDate(s string) (time.Time, bool) {
	for _, f := range []string{"1-2-2006", "2006-01-02", "01/02/2006"} {
		if t, err := time.Parse(f, strings.TrimSpace(s)); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// RoomFindings : docks / DisplayLink, projecteurs, HDMI-CEC, Miracast.
func RoomFindings(l i18n.Localizer, s *State, r Room) []report.Finding {
	var out []report.Finding
	add := func(m *Monitor, code string, sev report.Severity, ev map[string]string, args ...any) {
		key := code
		f := report.Finding{Code: code, Severity: sev, Title: l.T(key, args...), Source: "display", Evidence: ev}
		if m != nil {
			f.Subject = m.Label() + " (" + m.GDIName + ")"
		}
		if d := l.T(key + ".detail"); d != key+".detail" {
			f.Detail = d
		}
		if d := l.T(key + ".fix"); d != key+".fix" {
			f.Remediation = d
		}
		out = append(out, f)
	}
	// DisplayLink.
	dlAdapter := false
	for _, a := range s.Adapters {
		if !a.DisplayLink {
			continue
		}
		dlAdapter = true
		ev := map[string]string{"version": a.DriverVer, "date": a.DriverDate}
		add(nil, "mire.displaylink.driver", report.SevInfo, ev, a.Name, a.DriverVer, a.DriverDate)
		if d, ok := parseDriverDate(a.DriverDate); ok && s.CollectedAt.Sub(d) > DisplayLinkMaxAge {
			add(nil, "mire.displaylink.old", report.SevWarning, ev, d.Format("2006-01-02"))
		}
	}
	if !dlAdapter && r.DisplayLinkUSB() {
		add(nil, "mire.displaylink.nodriver", report.SevProblem, nil)
	}
	if r.USB4 {
		add(nil, "mire.dock.usb4", report.SevInfo, nil)
	}
	// Projecteurs et grands écrans.
	room := false
	for i := range s.Monitors {
		m := &s.Monitors[i]
		proj, tv := m.IsProjector(), m.IsTV()
		if !proj && !tv {
			continue
		}
		room = true
		nat, _ := m.EDID.Native()
		ev := map[string]string{"native": fmt.Sprintf("%dx%d", nat.HActive, nat.VActive), "current": fmt.Sprintf("%dx%d", m.Width, m.Height)}
		if proj {
			add(m, "mire.projector", report.SevInfo, ev, m.Label(), nat.HActive, nat.VActive)
		}
		if cloned(s, m) && nat.HActive > 0 && (m.Width != nat.HActive || m.Height != nat.VActive) {
			add(m, "mire.projector.clone", report.SevWarning, ev, m.Width, m.Height, nat.HActive, nat.VActive)
		}
		if m.Connector == "hdmi" && m.EDID.CTA != nil && (m.EDID.CTA.BasicAudio || len(m.EDID.CTA.Audio) > 0) && len(r.AudioOut) > 0 && !hasAudioFor(r, m) {
			add(m, "mire.hdmi.noaudio", report.SevWarning, nil, m.Label())
		}
	}
	if room || r.PulseEight() {
		if r.PulseEight() {
			add(nil, "mire.cec.pulseeight", report.SevInfo, nil)
		} else {
			add(nil, "mire.cec.unsupported", report.SevInfo, nil)
		}
		if mc := r.Miracast; mc != nil && !mc.Supported {
			add(nil, "mire.miracast.no", report.SevInfo, map[string]string{"graphics": fmt.Sprint(mc.Graphics), "wifi": fmt.Sprint(mc.WiFi)},
				l.T(map[bool]string{true: "app.yes", false: "app.no"}[mc.Graphics]), l.T(map[bool]string{true: "app.yes", false: "app.no"}[mc.WiFi]))
		}
	}
	return out
}

// Clé des sorties audio (points de terminaison de rendu).
const renderKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\MMDevices\Audio\Render`

// Propriétés lues : description (« Haut-parleurs ») et nom de l'interface
// (« EPSON PJ (Intel(R) Display Audio) »).
var audioProps = []string{"{a45c254e-df1c-4efd-8020-67d146a850e0},2", "{b3f8fa53-0004-438e-9003-51a46e139bfc},6"}

// AudioOutputs liste les sorties audio actives (DeviceState = 1).
func AudioOutputs(reg winutil.Registry) []string {
	keys, err := reg.Subkeys(winutil.HKLM, renderKey)
	if err != nil {
		return nil
	}
	var out []string
	for _, k := range keys {
		if st, ok := winutil.GetInt(reg, winutil.HKLM, renderKey+`\`+k, "DeviceState"); !ok || st != 1 {
			continue
		}
		var parts []string
		for _, p := range audioProps {
			if v, ok := winutil.GetString(reg, winutil.HKLM, renderKey+`\`+k+`\Properties`, p); ok && v != "" {
				parts = append(parts, v)
			}
		}
		if len(parts) > 0 {
			out = append(out, strings.Join(parts, " — "))
		}
	}
	return out
}
