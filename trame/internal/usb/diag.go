package usb

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
	_ "github.com/maxb1906/casse/trame/internal/loc" // catalogues
)

func hasProblem(code uint32) bool { return code != 0 }

// Analyze tire les constats de l'arbre USB.
func Analyze(l i18n.Localizer, t *Tree) []report.Finding {
	var out []report.Finding
	add := func(n *Node, code string, sev report.Severity, key string, ev map[string]string, args ...any) *report.Finding {
		f := report.Finding{Code: code, Severity: sev, Title: l.T(key, args...), Source: "usb", Evidence: ev}
		if n != nil {
			f.Subject = n.Label()
			if f.Evidence == nil {
				f.Evidence = map[string]string{}
			}
			if n.InstanceID != "" {
				f.Evidence["instance_id"] = n.InstanceID
			}
			if n.Device != nil {
				f.Evidence["vid_pid"] = VIDPID(n.Device.VID, n.Device.PID)
			}
			if n.Path != "" {
				f.Evidence["port"] = n.Path
			}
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
	devices := 0
	t.Walk(func(n, parent *Node) {
		if n.Kind == "device" || n.Kind == "hub" {
			devices++
		}
		// Statut de connexion anormal sur un port.
		switch ConnectionStatus[n.Connection] {
		case "failedEnumeration":
			add(n, "trame.conn.enum", report.SevProblem, "trame.conn.enum", nil, n.Path)
		case "generalFailure":
			add(n, "trame.conn.failure", report.SevProblem, "trame.conn.failure", nil, n.Path)
		case "overcurrent":
			add(n, "trame.conn.overcurrent", report.SevCritical, "trame.conn.overcurrent", nil, n.Path)
		case "notEnoughPower":
			add(n, "trame.conn.power", report.SevProblem, "trame.conn.power", nil, n.Path)
		case "notEnoughBandwidth":
			add(n, "trame.conn.bandwidth", report.SevProblem, "trame.conn.bandwidth", nil, n.Path)
		case "hubNestedTooDeeply":
			add(n, "trame.conn.nested", report.SevProblem, "trame.conn.nested", nil, n.Path)
		}
		// Code problème du Gestionnaire de périphériques.
		if hasProblem(n.Problem) {
			name := ProblemNames[n.Problem]
			key := "trame.prob." + strconv.Itoa(int(n.Problem))
			f := add(n, "trame.problem."+strconv.Itoa(int(n.Problem)), report.SevProblem, "trame.problem", map[string]string{"code": strconv.Itoa(int(n.Problem)), "cm_prob": name}, n.Problem, n.Label())
			if d := l.T(key); d != key {
				f.Detail = d
				f.Remediation = l.T(key + ".fix")
			}
			if n.Problem == 22 {
				f.Severity = report.SevInfo
			}
		}
		if n.Device == nil {
			return
		}
		d := n.Device
		// Puces série connues.
		if chip, ok := SerialChip(d.VID, d.PID, d.BcdDevice); ok {
			sev := report.SevInfo
			if chip.Key == "pl2303.eol" || chip.Key == "ftdi.bricked" || (strings.HasPrefix(chip.Key, "pl2303") && n.Problem == 10) {
				sev = report.SevProblem
			}
			f := add(n, "trame.chip."+chip.Key, sev, "trame.chip", map[string]string{"bcdDevice": BCD(d.BcdDevice), "driver": n.DriverVer, "com": n.COMPort}, chip.Family, n.COMPort)
			f.Detail = l.T("trame.chip." + chip.Key)
			f.Remediation = l.T("trame.chip." + chip.Key + ".fix")
		}
		// Docks / DisplayLink.
		if kind, ok := Dock(d.VID, n.Label()+" "+n.ProductName); ok {
			add(n, "trame.dock."+kind, report.SevInfo, "trame.dock."+kind, map[string]string{"firmware_bcd": BCD(d.BcdDevice)}, n.Label(), BCD(d.BcdDevice))
		}
		// Bande passante.
		ss := n.SSCapable || d.BcdUSB >= 0x0300
		if ss && n.Speed >= 0 && n.Speed < SpeedSuper && n.Connection == 1 {
			ev := map[string]string{"negotiated": n.Speed.String(), "bcdUSB": d.USBVersion(), "port_usb3": strconv.FormatBool(n.PortUSB3)}
			if n.HasV2 && n.PortUSB3 {
				add(n, "trame.bw.cable", report.SevWarning, "trame.bw.cable", ev, n.Label())
			} else if n.HasV2 {
				add(n, "trame.bw.port", report.SevWarning, "trame.bw.port", ev, n.Label())
			} else {
				add(n, "trame.bw.usb2", report.SevWarning, "trame.bw.usb2", ev, n.Label())
			}
		}
		if n.SSPCapable && n.SSOperating && !n.SSPOperating {
			add(n, "trame.bw.ssp", report.SevInfo, "trame.bw.ssp", nil, n.Label())
		}
		if d.BcdUSB >= 0x0200 && n.Speed == SpeedFull && n.Config != nil && bulkClass(n.Config) && n.Connection == 1 {
			add(n, "trame.bw.full", report.SevWarning, "trame.bw.full", map[string]string{"negotiated": n.Speed.String()}, n.Label())
		}
		// Alimentation.
		if n.Config != nil && parent != nil && parent.Hub != nil && !n.Config.SelfPowered {
			ma := n.Config.MaxPowerMA(n.Speed >= SpeedSuper)
			budget := 500
			if n.Speed >= SpeedSuper {
				budget = 900
			}
			if !parent.Hub.SelfPowered && !parent.Hub.Root {
				budget = 100
			}
			if ma > budget {
				add(n, "trame.power.over", report.SevWarning, "trame.power.over", map[string]string{"bMaxPower_mA": strconv.Itoa(ma), "budget_mA": strconv.Itoa(budget),
					"hub_self_powered": strconv.FormatBool(parent.Hub.SelfPowered)}, n.Label(), ma, budget)
			}
		}
		if n.Depth > 6 {
			add(n, "trame.depth", report.SevWarning, "trame.depth", nil, n.Depth)
		}
	})
	if t.SelectiveSusp != nil && *t.SelectiveSusp {
		add(nil, "trame.suspend.on", report.SevInfo, "trame.suspend.on", nil)
	}
	if t.ChargeRateMW != nil && *t.ChargeRateMW > 0 {
		add(nil, "trame.ucsi.charge", report.SevInfo, "trame.ucsi.charge", map[string]string{"rate_mW": strconv.Itoa(*t.ChargeRateMW)}, fmt.Sprintf("%.1f", float64(*t.ChargeRateMW)/1000))
	}
	if devices > 0 && len(out) == 0 {
		add(nil, "trame.ok", report.SevOK, "trame.ok", nil, devices)
	}
	return out
}

// bulkClass : classes pour lesquelles le Full Speed est une vraie limite
// (stockage, vidéo, réseau, imprimante, audio).
func bulkClass(c *ConfigDescriptor) bool {
	for _, i := range c.Interfaces {
		switch i.Class {
		case 0x08, 0x0E, 0x02, 0x0A, 0x07, 0xE0, 0x01:
			return true
		}
	}
	return false
}
