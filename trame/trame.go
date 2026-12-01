// Package trame est l'inspecteur USB, série et périphériques locaux de la
// suite Casse (cadrage §5.2).
package trame

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/casse/trame/internal/comdb"
	_ "github.com/maxb1906/casse/trame/internal/loc" // catalogues
	"github.com/maxb1906/casse/trame/internal/monitor"
	"github.com/maxb1906/casse/trame/internal/scanner"
	"github.com/maxb1906/casse/trame/internal/serial"
	"github.com/maxb1906/casse/trame/internal/usb"
	"github.com/maxb1906/casse/trame/internal/usbids"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/datadir"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
)

//go:embed frontend
var frontend embed.FS

// Tool renvoie la définition de Trame.
func Tool() *app.Tool {
	fe, _ := fs.Sub(frontend, "frontend")
	return &app.Tool{ID: "trame", Suite: "casse", TitleKey: "trame.title", Assets: fe, Width: 1240, Height: 820,
		Commands: []app.Command{
			{Name: "usb", Summary: "trame.cmd.usb", Usage: "[--tree]", Run: cmdUSB},
			{Name: "com", Summary: "trame.cmd.com", Usage: "[--holders]", Run: cmdCOM},
			{Name: "clean-com", Summary: "trame.cmd.cleancom", Usage: "[--remove <ID d'instance>]… [--free-orphans] [--restore-point]", Run: cmdCleanCOM},
			{Name: "serial", Summary: "trame.cmd.serial", Usage: "<COMx> [--baud 9600 --data 8 --parity N --stop 1 --flow none] [--profile sics] [--send TEXTE] [--duration 10s] [--record fichier] [--hex]", Run: cmdSerial},
			{Name: "loopback", Summary: "trame.cmd.loopback", Usage: "<COMx> [--baud 9600]", Run: cmdLoopback},
			{Name: "autobaud", Summary: "trame.cmd.autobaud", Usage: "<COMx> [--probe TEXTE]", Run: cmdAutobaud},
			{Name: "monitor", Summary: "trame.cmd.monitor", Usage: "[--duration 10m]", Run: cmdMonitor},
			{Name: "scanner-test", Summary: "trame.cmd.scanner", Usage: "[--reference TEXTE]", Run: cmdScanner},
		},
		Methods:  methods(),
		Contract: contract(),
	}
}

// ---------- rapports ----------

func treeText(t *usb.Tree) string {
	var sb strings.Builder
	var rec func(n *usb.Node, indent string)
	rec = func(n *usb.Node, indent string) {
		if n.Kind == "port" && n.Connection == 0 {
			return
		}
		label := n.Label()
		extra := ""
		if n.Device != nil {
			extra = fmt.Sprintf(" [%s] %s", usb.VIDPID(n.Device.VID, n.Device.PID), n.Speed)
		}
		if n.Problem != 0 {
			extra += fmt.Sprintf(" — code %d", n.Problem)
		}
		if n.COMPort != "" {
			extra += " — " + n.COMPort
		}
		port := ""
		if n.Port > 0 {
			port = fmt.Sprintf("[%d] ", n.Port)
		}
		if n.Kind == "port" {
			label = usb.ConnectionStatus[n.Connection]
		}
		fmt.Fprintf(&sb, "%s%s%s%s\n", indent, port, label, extra)
		for _, c := range n.Children {
			rec(c, indent+"  ")
		}
	}
	for _, c := range t.Controllers {
		rec(c, "")
	}
	return sb.String()
}

// USBReport produit le rapport USB.
func USBReport(c *app.Context) (*report.Report, *usb.Tree) {
	r := c.NewReport("trame.report.usb")
	t := usb.Enumerate()
	for _, f := range usb.Analyze(c.L, t) {
		r.Add(f)
	}
	tab := report.Table{Columns: []string{c.T("trame.s.device"), "VID/PID", c.T("trame.s.class"), c.T("trame.s.speed"), "USB", c.T("trame.s.power"), c.T("trame.s.driver"), "COM", c.T("trame.s.port")}}
	for _, n := range t.Devices() {
		if n.Device == nil {
			continue
		}
		pw := ""
		if n.Config != nil {
			pw = strconv.Itoa(n.Config.MaxPowerMA(n.Speed >= usb.SpeedSuper)) + " mA"
			if n.Config.SelfPowered {
				pw += " (" + c.T("trame.s.selfpowered") + ")"
			}
		}
		tab.Rows = append(tab.Rows, []string{n.Label(), usb.VIDPID(n.Device.VID, n.Device.PID) + " " + n.VendorName, n.ClassName, n.Speed.String(),
			n.Device.USBVersion(), pw, strings.TrimSpace(n.Service + " " + n.DriverVer), n.COMPort, n.Path})
	}
	r.AddSection(report.Section{ID: "usb-tree", Title: c.T("trame.s.tree"), Text: treeText(t)})
	r.AddSection(report.Section{ID: "usb-devices", Title: c.T("trame.s.devices"), Tables: []report.Table{tab}})
	v, _ := usbids.Load().Counts()
	r.Databases = append(r.Databases, report.Database{Name: "usb.ids (linux-usb.org)", Version: usbids.Load().Version, License: "BSD-3-Clause"})
	_ = v
	for k, e := range t.Errors {
		r.AddLimit(c.T("trame.limit.collect", k, e))
	}
	r.AddLimit(c.T("trame.limit.ucsi"))
	_ = r.SetData(t)
	return r, t
}

// COMReport produit le rapport ports COM / fantômes.
func COMReport(c *app.Context, withHolders bool) (*report.Report, *comdb.State) {
	r := c.NewReport("trame.report.com")
	s := comdb.Collect()
	for _, f := range comdb.Findings(c.L, s) {
		r.Add(f)
	}
	a := comdb.Analyze(s)
	ports, _ := serial.List()
	tab := report.Table{Columns: []string{c.T("trame.s.port"), c.T("trame.s.state")}}
	for _, p := range ports {
		st := c.T("trame.s.free")
		if serial.InUse(p) {
			st = c.T("trame.s.inuse")
		}
		tab.Rows = append(tab.Rows, []string{p, st})
	}
	ph := report.Table{Columns: []string{c.T("trame.s.device"), c.T("trame.s.class"), "COM", c.T("trame.s.instance")}}
	for _, p := range s.Phantoms {
		ph.Rows = append(ph.Rows, []string{p.Name, p.Class, p.PortName, p.InstanceID})
	}
	r.AddSection(report.Section{ID: "com", Title: c.T("trame.s.comports"), KV: [][2]string{
		{c.T("trame.s.reserved"), fmt.Sprint(a.Reserved)}, {c.T("trame.s.nextfree"), "COM" + strconv.Itoa(a.NextFree)}}, Tables: []report.Table{tab}})
	if len(s.Phantoms) > 0 {
		r.AddSection(report.Section{ID: "phantoms", Title: c.T("trame.s.phantoms"), Tables: []report.Table{ph}})
	}
	if withHolders {
		hs, err := serial.Holders("")
		if err != nil {
			r.AddLimit(err.Error())
		}
		for _, h := range hs {
			r.Add(report.Finding{Code: "trame.com.holder", Severity: report.SevInfo, Source: "handles", Subject: h.Port,
				Title: c.T("trame.com.holder", h.Port, h.Name, h.PID), Evidence: map[string]string{"device": h.Device, "path": h.Path}})
		}
		if !s.Elevated {
			r.AddLimit(c.T("trame.limit.holders"))
		}
	}
	if s.Error != "" {
		r.AddLimit(s.Error)
	}
	_ = r.SetData(map[string]any{"state": s, "analysis": a, "ports": ports})
	return r, s
}

// Bilan pour la console Casse : USB + ports COM.
func Bilan(c *app.Context) *report.Report {
	r, _ := USBReport(c)
	cr, _ := COMReport(c, false)
	for _, f := range cr.Findings {
		r.Add(f)
	}
	r.Sections = append(r.Sections, cr.Sections...)
	for _, l := range cr.Limits {
		r.AddLimit(l)
	}
	return r
}

// backupDir : sauvegardes dans trame-data/sauvegardes (contrat v2 : données
// à côté de l'exe, ou --data).
func backupDir() string { return datadir.Sub("trame", app.DataDir, "sauvegardes") }

// ---------- commandes CLI ----------

func cmdUSB(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("usb", flag.ContinueOnError)
	tree := f.Bool("tree", false, "")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	r, t := USBReport(c)
	if *tree {
		fmt.Fprint(c.Out, treeText(t))
	}
	return r, nil
}

func cmdCOM(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("com", flag.ContinueOnError)
	h := f.Bool("holders", false, "")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	r, _ := COMReport(c, *h)
	return r, nil
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func cmdCleanCOM(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("clean-com", flag.ContinueOnError)
	var rm multi
	f.Var(&rm, "remove", "")
	orphans := f.Bool("free-orphans", false, "")
	rp := f.Bool("restore-point", false, "")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	if len(rm) == 0 && !*orphans {
		return nil, app.Usagef("rien à nettoyer : --remove <ID> ou --free-orphans")
	}
	s := comdb.Collect()
	p := comdb.CleanPlan(c.L, s, comdb.NewOps(), rm, *orphans, backupDir(), *rp)
	res, err := safety.Execute(c, p, c.Confirm, c.Journal)
	r := c.NewReport("trame.report.com")
	if res != nil {
		r.Add(report.Finding{Code: "trame.clean", Severity: map[bool]report.Severity{true: report.SevOK, false: report.SevProblem}[err == nil],
			Title: c.T("safety.done", res.Done, res.Failed)})
	}
	return r, err
}

func bindSerial(f *flag.FlagSet) *serial.Config {
	cfg := serial.Default("")
	f.IntVar(&cfg.Baud, "baud", 9600, "")
	f.IntVar(&cfg.DataBits, "data", 8, "")
	f.StringVar(&cfg.Parity, "parity", "N", "")
	f.Float64Var(&cfg.StopBits, "stop", 1, "")
	f.StringVar(&cfg.Flow, "flow", "none", "")
	return &cfg
}

// Unescape interprète \r \n \t \xHH dans une commande saisie.
func Unescape(s string) []byte {
	var out []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			out = append(out, s[i])
			continue
		}
		i++
		switch s[i] {
		case 'r':
			out = append(out, '\r')
		case 'n':
			out = append(out, '\n')
		case 't':
			out = append(out, '\t')
		case 'x':
			if i+2 < len(s) {
				if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
					out = append(out, byte(v))
					i += 2
					continue
				}
			}
			out = append(out, 'x')
		default:
			out = append(out, s[i])
		}
	}
	return out
}

func cmdSerial(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("serial", flag.ContinueOnError)
	cfg := bindSerial(f)
	profile := f.String("profile", "", "")
	send := f.String("send", "", "")
	dur := f.Duration("duration", 10*time.Second, "")
	rec := f.String("record", "", "")
	hex := f.Bool("hex", false, "")
	pos, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, app.Usagef("port attendu (COM3)")
	}
	cfg.Port = pos[0]
	var prof serial.Profile
	if *profile != "" {
		p, ok := serial.FindProfile(*profile)
		if !ok {
			return nil, app.Usagef("profil inconnu : %s", *profile)
		}
		prof = p
		pc := p.Config
		pc.Port = cfg.Port
		*cfg = pc
		if *send == "" {
			*send = p.Probe
		}
	}
	if prof.ReadOnly && *send != "" {
		return nil, errors.New(c.T("trame.serial.readonly"))
	}
	port, err := serial.Open(*cfg)
	if err != nil {
		if serial.InUse(cfg.Port) {
			return nil, fmt.Errorf("%s : %w", c.T("trame.serial.inuse", cfg.Port), err)
		}
		return nil, err
	}
	defer func() { _ = port.Close() }()
	ctx, cancel := context.WithTimeout(c, *dur)
	defer cancel()
	s := &serial.Session{Port: port, OnData: func(ch serial.Chunk) {
		body := ch.Text
		if *hex {
			body = ch.Hex + "  " + ch.Text
		}
		fmt.Fprintf(c.Out, "%s %s %s\n", ch.Time.Format("15:04:05.000"), strings.ToUpper(ch.Dir), body)
		if prof.Parser == "sics" {
			if w, ok := serial.ParseSICS(string(ch.Data)); ok {
				fmt.Fprintf(c.Out, "    → %s %s (%s)\n", w.Value, w.Unit, map[bool]string{true: "stable", false: w.Status}[w.Stable])
			}
		}
	}}
	if *rec != "" {
		if err := s.Record(*rec); err != nil {
			return nil, err
		}
	}
	s.Start(ctx)
	if *send != "" {
		if err := s.Send(Unescape(*send)); err != nil {
			return nil, err
		}
	}
	<-ctx.Done()
	s.Stop()
	return nil, nil
}

func cmdLoopback(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("loopback", flag.ContinueOnError)
	cfg := bindSerial(f)
	pos, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, app.Usagef("port attendu (COM3)")
	}
	cfg.Port = pos[0]
	return loopbackReport(c, *cfg)
}

func loopbackReport(c *app.Context, cfg serial.Config) (*report.Report, error) {
	port, err := serial.Open(cfg)
	if err != nil {
		return nil, err
	}
	defer func() { _ = port.Close() }()
	res, err := serial.Loopback(port, 256, 3*time.Second)
	if err != nil {
		return nil, err
	}
	r := c.NewReport("trame.report.serial")
	ev := map[string]string{"sent": strconv.Itoa(res.Sent), "received": strconv.Itoa(res.Received), "errors": strconv.Itoa(res.Errors), "config": cfg.String()}
	switch {
	case res.OK:
		r.Add(report.Finding{Code: "trame.loop.ok", Severity: report.SevOK, Subject: cfg.Port, Title: c.T("trame.loop.ok", res.Latency.Milliseconds()), Evidence: ev})
	case res.Received == 0:
		r.Add(report.Finding{Code: "trame.loop.none", Severity: report.SevProblem, Subject: cfg.Port, Title: c.T("trame.loop.none"), Detail: c.T("trame.loop.none.detail"), Evidence: ev})
	default:
		r.Add(report.Finding{Code: "trame.loop.errors", Severity: report.SevProblem, Subject: cfg.Port, Title: c.T("trame.loop.errors", res.Errors, res.Sent), Detail: c.T("trame.loop.errors.detail"), Evidence: ev})
	}
	_ = r.SetData(res)
	return r, nil
}

func cmdAutobaud(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("autobaud", flag.ContinueOnError)
	cfg := bindSerial(f)
	probe := f.String("probe", "", "")
	pos, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, app.Usagef("port attendu (COM3)")
	}
	cfg.Port = pos[0]
	return autobaudReport(c, *cfg, *probe)
}

func autobaudReport(c *app.Context, cfg serial.Config, probe string) (*report.Report, error) {
	port, err := serial.Open(cfg)
	if err != nil {
		return nil, err
	}
	defer func() { _ = port.Close() }()
	best, all, err := serial.DetectBaud(c, port, nil, Unescape(probe), 700*time.Millisecond)
	r := c.NewReport("trame.report.serial")
	tab := report.Table{Columns: []string{c.T("trame.s.baud"), c.T("trame.s.bytes"), c.T("trame.s.printable"), c.T("trame.s.sample")}}
	for _, b := range all {
		tab.Rows = append(tab.Rows, []string{strconv.Itoa(b.Baud), strconv.Itoa(b.Bytes), fmt.Sprintf("%.0f %%", b.Printable*100), b.Sample})
	}
	r.AddSection(report.Section{ID: "autobaud", Title: c.T("trame.s.autobaud"), Tables: []report.Table{tab}})
	if err != nil {
		r.Add(report.Finding{Code: "trame.autobaud.none", Severity: report.SevWarning, Subject: cfg.Port, Title: c.T("trame.autobaud.none"), Detail: err.Error()})
		return r, nil
	}
	sev := report.SevOK
	if best.Printable < 0.9 {
		sev = report.SevWarning
	}
	r.Add(report.Finding{Code: "trame.autobaud.found", Severity: sev, Subject: cfg.Port, Title: c.T("trame.autobaud.found", best.Baud, best.Printable*100), Evidence: map[string]string{"sample": best.Sample}})
	_ = r.SetData(map[string]any{"best": best, "all": all})
	return r, nil
}

func cmdMonitor(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("monitor", flag.ContinueOnError)
	dur := f.Duration("duration", 10*time.Minute, "")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(c, *dur)
	defer cancel()
	var evs []monitor.Event
	fmt.Fprintln(c.Out, c.T("trame.monitor.started"))
	err := monitor.Run(ctx, monitor.USBDevices, 500*time.Millisecond, func(e monitor.Event) {
		evs = append(evs, e)
		fmt.Fprintf(c.Out, "%s %-8s %s  %s\n", e.Time.Format("15:04:05.000"), c.T("trame.monitor."+e.Kind), e.Dev.Name, e.Dev.InstanceID)
	})
	if err != nil {
		return nil, err
	}
	return monitorReport(c, evs), nil
}

func monitorReport(c *app.Context, evs []monitor.Event) *report.Report {
	r := c.NewReport("trame.report.monitor")
	tab := report.Table{Columns: []string{c.T("trame.s.time"), c.T("trame.s.event"), c.T("trame.s.device"), c.T("trame.s.instance")}}
	for _, e := range evs {
		tab.Rows = append(tab.Rows, []string{e.Time.Format("15:04:05.000"), c.T("trame.monitor." + e.Kind), e.Dev.Name, e.Dev.InstanceID})
	}
	r.AddSection(report.Section{ID: "monitor", Title: c.T("trame.s.monitor"), Tables: []report.Table{tab}})
	names := map[string]string{}
	for _, e := range evs {
		names[e.Dev.InstanceID] = e.Dev.Name
	}
	for id, n := range monitor.Flapping(evs, time.Hour, 2) {
		r.Add(report.Finding{Code: "trame.monitor.flapping", Severity: report.SevProblem, Subject: names[id], Title: c.T("trame.monitor.flapping", names[id], n),
			Detail: c.T("trame.monitor.flapping.detail"), Remediation: c.T("trame.monitor.flapping.fix"), Evidence: map[string]string{"instance_id": id}})
	}
	if len(r.Findings) == 0 {
		r.Add(report.Finding{Code: "trame.monitor.count", Severity: report.SevInfo, Title: c.T("trame.monitor.count", len(evs))})
	}
	_ = r.SetData(evs)
	return r
}

func cmdScanner(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("scanner-test", flag.ContinueOnError)
	ref := f.String("reference", scanner.DefaultReference, "")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	fmt.Fprintln(c.Out, c.T("trame.scanner.cli", *ref))
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return scannerReport(c, *ref, line), nil
}

func pcLayout() string {
	if l := scanner.LayoutByKLID(scanner.CurrentKLID()); l != nil {
		return l.ID
	}
	return ""
}

func scannerReport(c *app.Context, ref, received string) *report.Report {
	d := scanner.Analyze(ref, received, pcLayout())
	r := c.NewReport("trame.report.scanner")
	r.Add(scanner.Finding(c.L, d))
	_ = r.SetData(d)
	return r
}

// ---------- GUI ----------

type serialState struct {
	mu   sync.Mutex
	port serial.Port
	sess *serial.Session
	prof serial.Profile
}

type monState struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	events []monitor.Event
}

func methods() map[string]app.Method {
	ss := &serialState{}
	ms := &monState{}
	return map[string]app.Method{
		"usb": func(c *app.Context, _ json.RawMessage) (any, error) {
			r, t := USBReport(c)
			c.FinishReport(r)
			return map[string]any{"report": r, "tree": t}, nil
		},
		"com": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Holders bool `json:"holders"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			r, s := COMReport(c, x.Holders)
			c.FinishReport(r)
			return map[string]any{"report": r, "state": s, "analysis": comdb.Analyze(s)}, nil
		},
		"com.clean": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Remove       []string `json:"remove"`
				FreeOrphans  bool     `json:"free_orphans"`
				RestorePoint bool     `json:"restore_point"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			p := comdb.CleanPlan(c.L, comdb.Collect(), comdb.NewOps(), x.Remove, x.FreeOrphans, backupDir(), x.RestorePoint)
			res, err := safety.Execute(c, p, c.Confirm, c.Journal)
			if err != nil && !errors.Is(err, safety.ErrRefused) {
				return res, err
			}
			return res, nil
		},
		"serial.ports": func(c *app.Context, _ json.RawMessage) (any, error) {
			ps, err := serial.List()
			return map[string]any{"ports": ps, "profiles": serial.Profiles}, err
		},
		"serial.open": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				serial.Config
				Profile string `json:"profile"`
				Record  bool   `json:"record"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			ss.mu.Lock()
			defer ss.mu.Unlock()
			if ss.sess != nil {
				ss.sess.Stop()
				_ = ss.port.Close()
				ss.sess, ss.port = nil, nil
			}
			ss.prof = serial.Profile{}
			if p, ok := serial.FindProfile(x.Profile); ok {
				ss.prof = p
			}
			p, err := serial.Open(x.Config)
			if err != nil {
				if serial.InUse(x.Port) {
					hs, _ := serial.Holders(x.Port)
					return map[string]any{"in_use": true, "holders": hs}, fmt.Errorf("%s", c.T("trame.serial.inuse", x.Port))
				}
				return nil, err
			}
			ss.port = p
			parser := ss.prof.Parser
			ss.sess = &serial.Session{Port: p, OnData: func(ch serial.Chunk) {
				ev := map[string]any{"chunk": ch}
				switch parser {
				case "sics":
					if w, ok := serial.ParseSICS(string(ch.Data)); ok {
						ev["weight"] = w
					}
				case "weight":
					if w, ok := serial.ParseWeight(string(ch.Data)); ok {
						ev["weight"] = w
					}
				}
				c.Emit("trame:serial", ev)
			}}
			var recPath string
			if x.Record {
				recPath = filepath.Join(backupDir(), "..", "sessions", "serie-"+strings.ReplaceAll(x.Port, `\`, "")+"-"+time.Now().Format("20060102-150405")+".txt")
				_ = os.MkdirAll(filepath.Dir(recPath), 0o700)
				if err := ss.sess.Record(recPath); err != nil {
					recPath = ""
				}
			}
			ss.sess.Start(context.Background())
			return map[string]any{"config": p.Config(), "record": recPath, "read_only": ss.prof.ReadOnly, "probe": ss.prof.Probe}, nil
		},
		"serial.send": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Text string `json:"text"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			ss.mu.Lock()
			defer ss.mu.Unlock()
			if ss.sess == nil {
				return nil, errors.New(c.T("trame.serial.closed"))
			}
			if ss.prof.ReadOnly {
				return nil, errors.New(c.T("trame.serial.readonly"))
			}
			return nil, ss.sess.Send(Unescape(x.Text))
		},
		"serial.lines": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				DTR *bool `json:"dtr"`
				RTS *bool `json:"rts"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			ss.mu.Lock()
			defer ss.mu.Unlock()
			if ss.port == nil {
				return nil, errors.New(c.T("trame.serial.closed"))
			}
			if x.DTR != nil {
				if err := ss.port.SetDTR(*x.DTR); err != nil {
					return nil, err
				}
			}
			if x.RTS != nil {
				if err := ss.port.SetRTS(*x.RTS); err != nil {
					return nil, err
				}
			}
			return ss.port.Lines()
		},
		"serial.close": func(c *app.Context, _ json.RawMessage) (any, error) {
			ss.mu.Lock()
			defer ss.mu.Unlock()
			if ss.sess != nil {
				ss.sess.Stop()
				_ = ss.port.Close()
				ss.sess, ss.port = nil, nil
			}
			return true, nil
		},
		"serial.loopback": func(c *app.Context, a json.RawMessage) (any, error) {
			var x serial.Config
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			r, err := loopbackReport(c, x)
			if err != nil {
				return nil, err
			}
			c.FinishReport(r)
			return r, nil
		},
		"serial.autobaud": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				serial.Config
				Probe string `json:"probe"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			r, err := autobaudReport(c, x.Config, x.Probe)
			if err != nil {
				return nil, err
			}
			c.FinishReport(r)
			return r, nil
		},
		"monitor.start": func(c *app.Context, _ json.RawMessage) (any, error) {
			ms.mu.Lock()
			defer ms.mu.Unlock()
			if ms.cancel != nil {
				return true, nil
			}
			ctx, cancel := context.WithCancel(context.Background())
			ms.cancel = cancel
			ms.events = nil
			go func() {
				_ = monitor.Run(ctx, monitor.USBDevices, 500*time.Millisecond, func(e monitor.Event) {
					ms.mu.Lock()
					ms.events = append(ms.events, e)
					ms.mu.Unlock()
					c.Emit("trame:usb", e)
				})
			}()
			hist, _ := monitor.History(24 * time.Hour)
			return map[string]any{"history": hist}, nil
		},
		"monitor.stop": func(c *app.Context, _ json.RawMessage) (any, error) {
			ms.mu.Lock()
			if ms.cancel != nil {
				ms.cancel()
				ms.cancel = nil
			}
			evs := append([]monitor.Event(nil), ms.events...)
			ms.mu.Unlock()
			r := monitorReport(c, evs)
			c.FinishReport(r)
			return r, nil
		},
		"scanner.reference": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Reference string `json:"reference"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			if x.Reference == "" {
				x.Reference = scanner.DefaultReference
			}
			svg, err := scanner.SVG(x.Reference, 3, 110)
			if err != nil {
				return nil, err
			}
			klid := scanner.CurrentKLID()
			name := ""
			if l := scanner.LayoutByKLID(klid); l != nil {
				name = l.Name
			}
			return map[string]any{"reference": x.Reference, "svg": svg, "klid": klid, "layout": name}, nil
		},
		"scanner.analyze": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Reference string `json:"reference"`
				Received  string `json:"received"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			r := scannerReport(c, x.Reference, x.Received)
			c.FinishReport(r)
			return r, nil
		},
	}
}
