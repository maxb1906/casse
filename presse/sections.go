package presse

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/casse/presse/internal/diag"
	"github.com/maxb1906/casse/presse/internal/discover"
	"github.com/maxb1906/casse/presse/internal/mib"
	"github.com/maxb1906/casse/presse/internal/spooler"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
)

// probeSection construit la section détaillée d'une imprimante.
func probeSection(l i18n.Localizer, r *diag.Result) report.Section {
	vendor, model, serial := r.Identity()
	s := report.Section{ID: "printer-" + r.Target, Title: r.Subject()}
	ports := make([]string, len(r.Ports))
	for i, p := range r.Ports {
		ports[i] = strconv.Itoa(p)
	}
	kv := [][2]string{{l.T("presse.s.ip"), r.Target}, {l.T("presse.fleet.col.vendor"), vendor}, {l.T("presse.fleet.col.model"), model},
		{l.T("presse.fleet.col.serial"), serial}, {l.T("presse.s.ports"), strings.Join(ports, ", ")}}
	if r.SNMP != nil {
		p := r.SNMP
		kv = append(kv, [2]string{"SNMP", r.SNMPConfig}, [2]string{l.T("presse.fleet.col.mac"), p.MAC}, [2]string{l.T("presse.fleet.col.location"), p.Location},
			[2]string{l.T("presse.s.status"), p.DeviceStatus + " / " + p.PrinterStatus}, [2]string{"sysDescr", p.SysDescr})
		if p.LifeCount >= 0 {
			kv = append(kv, [2]string{l.T("presse.fleet.col.total"), strconv.FormatInt(p.LifeCount, 10)})
		}
		if len(p.Errors) > 0 {
			kv = append(kv, [2]string{"hrPrinterDetectedErrorState", strings.Join(p.Errors, ", ") + " (0x" + p.ErrorsRaw + ")"})
		}
	}
	if r.IPP != nil {
		kv = append(kv, [2]string{"IPP", r.IPP.URI + " — " + r.IPP.State + " " + strings.Join(r.IPP.StateReasons, ",")},
			[2]string{l.T("presse.s.formats"), strings.Join(r.IPP.Formats, ", ")}, [2]string{"Firmware", strings.Join(r.IPP.Firmware, ", ")})
	}
	if r.PJL != nil {
		st := ""
		if r.PJL.Status != nil {
			st = fmt.Sprintf("%d %s", r.PJL.Status.Code, r.PJL.Status.Display)
		}
		kv = append(kv, [2]string{"PJL", strings.TrimSpace(r.PJL.ID + " — " + st)})
	}
	s.KV = clean(kv)
	if r.SNMP != nil {
		p := r.SNMP
		if len(p.Supplies) > 0 {
			t := report.Table{Columns: []string{l.T("presse.s.supply"), l.T("presse.s.type"), l.T("presse.s.level"), l.T("presse.s.raw"), l.T("presse.s.color")}}
			for _, su := range p.Supplies {
				t.Rows = append(t.Rows, []string{su.Description, su.Type + " / " + su.Class, diag.LevelText(l, su.Level),
					fmt.Sprintf("%d / %d %s", su.Level.Raw, su.Level.Max, su.Unit), su.Colorant})
			}
			s.Tables = append(s.Tables, t)
		}
		if len(p.Trays) > 0 {
			t := report.Table{Columns: []string{l.T("presse.s.tray"), l.T("presse.s.type"), l.T("presse.s.level"), l.T("presse.s.raw")}}
			for _, tr := range p.Trays {
				t.Rows = append(t.Rows, []string{tr.Name, tr.Type, diag.LevelText(l, tr.Level), fmt.Sprintf("%d / %d", tr.Level.Raw, tr.Level.Max)})
			}
			s.Tables = append(s.Tables, t)
		}
		if len(p.Alerts) > 0 {
			t := report.Table{Columns: []string{l.T("presse.s.alert"), l.T("presse.s.code"), l.T("presse.s.group"), l.T("presse.s.age")}}
			for _, a := range p.Alerts {
				t.Rows = append(t.Rows, []string{a.Description, fmt.Sprintf("%d %s", a.Code, a.CodeName), a.Group + " / " + a.Severity, diag.Age(l, a.AgeSeconds)})
			}
			s.Tables = append(s.Tables, t)
		}
		if len(p.Counters) > 0 {
			cs := append([]mib.Counter(nil), p.Counters...)
			mib.SortCounters(cs)
			t := report.Table{Columns: []string{l.T("presse.s.counter"), l.T("presse.s.value"), "OID"}}
			for _, c := range cs {
				name := c.Name
				if c.Vendor {
					name += " *"
				}
				t.Rows = append(t.Rows, []string{name, strconv.FormatInt(c.Value, 10), c.OID})
			}
			s.Tables = append(s.Tables, t)
		}
	}
	if r.IPP != nil && len(r.IPPJobs) > 0 {
		t := report.Table{Columns: []string{"ID", l.T("presse.s.document"), l.T("presse.s.user"), l.T("presse.s.status")}}
		for _, j := range r.IPPJobs {
			t.Rows = append(t.Rows, []string{strconv.Itoa(j.ID), j.Name, j.User, j.State + " " + strings.Join(j.Reasons, ",")})
		}
		s.Tables = append(s.Tables, t)
	}
	return s
}

func clean(kv [][2]string) [][2]string {
	var out [][2]string
	for _, p := range kv {
		if strings.TrimSpace(p[1]) != "" && strings.TrimSpace(p[1]) != "/" {
			out = append(out, p)
		}
	}
	return out
}

// spoolerSections décrit le spouleur.
func spoolerSections(l i18n.Localizer, s *spooler.Snapshot) []report.Section {
	var out []report.Section
	q := report.Table{Columns: []string{l.T("presse.s.queue"), l.T("presse.s.driver"), l.T("presse.s.port"), l.T("presse.s.status"), l.T("presse.s.jobs")}}
	for _, x := range s.Queues {
		name := x.Name
		if x.Default {
			name += " ★"
		}
		if x.Shared {
			name += " (" + l.T("presse.s.shared") + " " + x.ShareName + ")"
		}
		q.Rows = append(q.Rows, []string{name, x.Driver, x.Port, strings.Join(x.StatusText, ", "), strconv.Itoa(x.Jobs)})
	}
	p := report.Table{Columns: []string{l.T("presse.s.port"), l.T("presse.s.type"), l.T("presse.s.host"), l.T("presse.s.reachable")}}
	for _, x := range s.Ports {
		if x.Kind == "file" || x.Kind == "local" {
			continue
		}
		reach := ""
		if x.Reachable != nil {
			reach = map[bool]string{true: l.T("app.yes"), false: l.T("app.no")}[*x.Reachable]
		}
		host := x.Host
		if x.PortNumber != 0 {
			host += ":" + strconv.Itoa(x.PortNumber) + " " + x.Protocol
		}
		p.Rows = append(p.Rows, []string{x.Name, x.Kind, host, reach})
	}
	d := report.Table{Columns: []string{l.T("presse.s.driver"), l.T("presse.s.env"), "Type", l.T("presse.s.provider"), l.T("presse.s.version"), l.T("presse.s.date")}}
	drivers := append([]spooler.Driver(nil), s.Drivers...)
	sort.Slice(drivers, func(i, j int) bool { return drivers[i].Name < drivers[j].Name })
	for _, x := range drivers {
		date := ""
		if !x.Date.IsZero() {
			date = x.Date.Format("2006-01-02")
		}
		d.Rows = append(d.Rows, []string{x.Name, x.Environment, "v" + strconv.Itoa(int(x.Version)), x.Provider, x.DriverVer, date})
	}
	j := report.Table{Columns: []string{l.T("presse.s.queue"), "ID", l.T("presse.s.document"), l.T("presse.s.user"), l.T("presse.s.status"), l.T("presse.s.submitted")}}
	for _, x := range s.Jobs {
		j.Rows = append(j.Rows, []string{x.Printer, strconv.Itoa(int(x.ID)), x.Document, x.User, strings.Join(x.StatusTxt, ","), x.Submitted.Local().Format("2006-01-02 15:04")})
	}
	comp := report.Table{Columns: []string{l.T("presse.s.component"), "DLL", l.T("presse.s.builtin")}}
	for _, m := range append(append([]spooler.Component{}, s.Monitors...), s.Processors...) {
		comp.Rows = append(comp.Rows, []string{m.Name, m.DLL, map[bool]string{true: l.T("app.yes"), false: l.T("app.no")}[m.Builtin]})
	}
	main := report.Section{ID: "spooler", Title: l.T("presse.s.spooler"), KV: clean([][2]string{
		{l.T("presse.s.service"), s.Service.State + " / " + s.Service.StartType}, {l.T("presse.s.spooldir"), s.SpoolDir},
		{l.T("presse.s.spoolfiles"), strconv.Itoa(len(s.SpoolFiles))}, {"PrintIsolationHost", strconv.Itoa(s.IsolationHosts)}}),
		Tables: []report.Table{q}}
	out = append(out, main)
	out = append(out, report.Section{ID: "ports", Title: l.T("presse.s.ports"), Tables: []report.Table{p}})
	if len(s.Jobs) > 0 {
		out = append(out, report.Section{ID: "jobs", Title: l.T("presse.s.jobs"), Tables: []report.Table{j}})
	}
	out = append(out, report.Section{ID: "drivers", Title: l.T("presse.s.drivers"), Tables: []report.Table{d}})
	out = append(out, report.Section{ID: "components", Title: l.T("presse.s.components"), Tables: []report.Table{comp}})
	return out
}

func discoverSection(l i18n.Localizer, devs []discover.Device) report.Section {
	t := report.Table{Columns: []string{l.T("presse.s.ip"), l.T("presse.fleet.col.vendor"), l.T("presse.fleet.col.model"), l.T("presse.fleet.col.serial"),
		l.T("presse.s.name"), l.T("presse.fleet.col.location"), l.T("presse.s.ports"), l.T("presse.s.sources")}}
	for _, d := range devs {
		ps := make([]string, len(d.Ports))
		for i, p := range d.Ports {
			ps[i] = strconv.Itoa(p)
		}
		t.Rows = append(t.Rows, []string{d.IP, d.Vendor, d.Model, d.Serial, d.Name, d.Location, strings.Join(ps, ","), strings.Join(d.Sources, ",")})
	}
	return report.Section{ID: "discovery", Title: l.T("presse.s.discovery", len(devs)), Tables: []report.Table{t}}
}

// sharedSection : files partagées d'un serveur d'impression.
func sharedSection(l i18n.Localizer, s *spooler.Snapshot) report.Section {
	ver := map[string]uint32{}
	for _, d := range s.Drivers {
		if d.Environment == "Windows x64" || ver[strings.ToLower(d.Name)] == 0 {
			ver[strings.ToLower(d.Name)] = d.Version
		}
	}
	t := report.Table{Columns: []string{l.T("presse.s.queue"), l.T("presse.s.share"), l.T("presse.s.driver"), "Type", l.T("presse.s.published"), l.T("presse.s.location"), l.T("presse.s.port")}}
	for _, q := range s.Queues {
		if !q.Shared || q.Network {
			continue
		}
		pub := map[bool]string{true: l.T("app.yes"), false: l.T("app.no")}[q.Attributes&spooler.AttrPublished != 0]
		t.Rows = append(t.Rows, []string{q.Name, q.ShareName, q.Driver, "v" + strconv.Itoa(int(ver[strings.ToLower(q.Driver)])), pub, q.Location, q.Port})
	}
	return report.Section{ID: "shared", Title: l.T("presse.s.sharedqueues"), Tables: []report.Table{t}}
}
