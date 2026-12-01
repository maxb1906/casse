package display

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/maxb1906/casse/mire/internal/loc" // catalogues
	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
)

// Label rend le nom d'un écran.
func (m Monitor) Label() string {
	if m.EDID != nil && m.EDID.Name != "" {
		return m.EDID.Name
	}
	if m.FriendlyName != "" {
		return m.FriendlyName
	}
	return m.GDIName
}

// connectorLimits : fréquence max d'une sortie HDMI 1.4 (340 MHz TMDS).
const hdmi14MaxMHz = 340

// Analyze tire les constats.
func Analyze(l i18n.Localizer, s *State) []report.Finding {
	var out []report.Finding
	add := func(m *Monitor, code string, sev report.Severity, key string, ev map[string]string, args ...any) *report.Finding {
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
		return &out[len(out)-1]
	}
	for _, a := range s.Adapters {
		ev := map[string]string{"driver": a.DriverVer, "date": a.DriverDate, "service": a.Service}
		if a.Basic {
			add(nil, "mire.adapter.basic", report.SevProblem, "mire.adapter.basic", ev, a.Name)
		}
		if a.Problem != 0 {
			add(nil, "mire.adapter.problem", report.SevProblem, "mire.adapter.problem", ev, a.Name, a.Problem)
		}
	}
	dpis := map[int]bool{}
	for i := range s.Monitors {
		m := &s.Monitors[i]
		dpis[m.Scale] = true
		ev := map[string]string{"current": fmt.Sprintf("%dx%d @ %.2f Hz", m.Width, m.Height, m.Refresh), "connector": m.Connector}
		if m.EDID == nil {
			add(m, "mire.edid.missing", report.SevWarning, "mire.edid.missing", map[string]string{"error": m.EDIDError})
		} else {
			e := m.EDID
			for _, p := range e.Problems {
				switch {
				case strings.HasPrefix(p, "checksum") || p == "header" || p == "manufacturer" || p == "truncated":
					add(m, "mire.edid.corrupt", report.SevWarning, "mire.edid.corrupt", map[string]string{"problem": p, "edid": e.Hex})
				case p == "generic":
					add(m, "mire.edid.generic", report.SevWarning, "mire.edid.generic", map[string]string{"manufacturer": e.Manufacturer, "name": e.Name})
				}
			}
			if nat, ok := e.Native(); ok && nat.HActive > 0 {
				ev["native"] = fmt.Sprintf("%dx%d", nat.HActive, nat.VActive)
				rotatedNative := m.Rotation%180 != 0 && m.Width == nat.VActive && m.Height == nat.HActive
				if (m.Width != nat.HActive || m.Height != nat.VActive) && !rotatedNative {
					add(m, "mire.res.nonnative", report.SevProblem, "mire.res.nonnative", ev, m.Width, m.Height, nat.HActive, nat.VActive)
				} else {
					max := e.MaxRefreshAt(nat.HActive, nat.VActive)
					if e.Range != nil && float64(e.Range.MaxVHz) > max && e.Continuous {
						// plage continue annoncée : on reste sur les modes explicites (fiables)
						_ = max
					}
					if max > 0 && m.Refresh > 0 && m.Refresh+1 < max {
						f := add(m, "mire.refresh.low", report.SevWarning, "mire.refresh.low", ev, fmtHz(m.Refresh), fmtHz(max))
						f.Evidence["max_refresh"] = fmtHz(max)
						f.Detail = refreshCause(l, m, nat.PixelClockK, max)
					}
				}
			}
			if e.BitsPerColor > 8 && m.BitsPerColor > 0 && m.BitsPerColor < e.BitsPerColor && !m.HDREnabled {
				add(m, "mire.depth", report.SevInfo, "mire.depth", nil, m.BitsPerColor, e.BitsPerColor)
			}
		}
		switch m.ColorEncoding {
		case "ycbcr422", "ycbcr420":
			add(m, "mire.color.ycbcr", report.SevWarning, "mire.color.ycbcr", map[string]string{"encoding": m.ColorEncoding})
		}
		if m.HDRSupported && !m.HDREnabled {
			add(m, "mire.hdr.off", report.SevInfo, "mire.hdr.off", nil)
		}
		if m.Connector == "displaylink" {
			add(m, "mire.displaylink", report.SevInfo, "mire.displaylink", nil)
		}
		if m.Interlaced {
			add(m, "mire.interlaced", report.SevWarning, "mire.interlaced", nil)
		}
		if m.HDCP != nil && m.HDCP.Determined && m.HDCP.Supported != nil && !*m.HDCP.Supported {
			add(m, "mire.hdcp.none", report.SevInfo, "mire.hdcp.none", nil)
		}
	}
	if len(dpis) > 1 && len(s.Monitors) > 1 {
		var sc []string
		for _, m := range s.Monitors {
			sc = append(sc, fmt.Sprintf("%s %d %%", m.GDIName, m.Scale))
		}
		f := add(nil, "mire.dpi.mixed", report.SevWarning, "mire.dpi.mixed", map[string]string{"scales": strings.Join(sc, ", ")}, strings.Join(sc, ", "))
		var apps []string
		for _, a := range s.Apps {
			if a.Awareness == "unaware" || a.Awareness == "system" {
				apps = append(apps, a.Name)
			}
		}
		sort.Strings(apps)
		apps = uniq(apps)
		if len(apps) > 0 {
			f.Detail += " " + l.T("mire.dpi.apps", strings.Join(apps, ", "))
		}
	}
	// TDR.
	if n := len(s.TDRs); n > 0 {
		last := s.TDRs[0].Time
		for _, t := range s.TDRs {
			if t.Time.After(last) {
				last = t.Time
			}
		}
		sev := report.SevWarning
		if n >= 3 {
			sev = report.SevProblem
		}
		drv := ""
		for _, a := range s.Adapters {
			if !a.Basic && a.DriverVer != "" {
				drv = a.Name + " " + a.DriverVer + " (" + a.DriverDate + ")"
				break
			}
		}
		add(nil, "mire.tdr", sev, "mire.tdr", map[string]string{"last": last.Format(time.RFC3339), "driver": drv}, n, drv)
	}
	if len(out) == 0 && len(s.Monitors) > 0 {
		add(nil, "mire.ok", report.SevOK, "mire.ok", nil, len(s.Monitors))
	}
	return out
}

func fmtHz(f float64) string {
	if math.Abs(f-math.Round(f)) < 0.05 {
		return strconv.Itoa(int(math.Round(f)))
	}
	return strconv.FormatFloat(f, 'f', 2, 64)
}

// refreshCause explique une fréquence plafonnée selon le connecteur.
func refreshCause(l i18n.Localizer, m *Monitor, nativeClockK int, max float64) string {
	switch m.Connector {
	case "hdmi":
		// Estimation de l'horloge requise à la fréquence max.
		if nativeClockK > 0 && m.Refresh > 0 {
			need := float64(nativeClockK) / 1000 * max / m.Refresh
			if need > hdmi14MaxMHz {
				return l.T("mire.refresh.hdmi14", int(need))
			}
		}
		return l.T("mire.refresh.hdmi")
	case "dp", "dp-embedded":
		return l.T("mire.refresh.dp")
	case "displaylink":
		return l.T("mire.refresh.displaylink")
	case "dvi":
		return l.T("mire.refresh.dvi")
	}
	return l.T("mire.refresh.generic")
}

func uniq(s []string) []string {
	var out []string
	for i, x := range s {
		if i == 0 || x != s[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// ConnectorName : DISPLAYCONFIG_VIDEO_OUTPUT_TECHNOLOGY → nom.
func ConnectorName(v uint32) string {
	switch v {
	case 0:
		return "vga"
	case 4:
		return "dvi"
	case 5:
		return "hdmi"
	case 6:
		return "lvds"
	case 10:
		return "dp"
	case 11:
		return "dp-embedded"
	case 12:
		return "udi"
	case 13:
		return "udi-embedded"
	case 15:
		return "miracast"
	case 16:
		return "indirect-wired"
	case 17:
		return "indirect-virtual"
	case 18:
		return "dp-usb-tunnel"
	case 0x80000000:
		return "internal"
	}
	return "other"
}
