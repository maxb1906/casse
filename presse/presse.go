// Package presse est l'outil de diagnostic d'impression et d'imprimantes
// réseau de la suite Casse (cadrage §5.1).
package presse

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/maxb1906/socle/v2/datadir"
	"io/fs"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/casse/presse/internal/diag"
	"github.com/maxb1906/casse/presse/internal/discover"
	"github.com/maxb1906/casse/presse/internal/fleet"
	"github.com/maxb1906/casse/presse/internal/ipp"
	_ "github.com/maxb1906/casse/presse/internal/loc" // catalogues
	"github.com/maxb1906/casse/presse/internal/lpd"
	"github.com/maxb1906/casse/presse/internal/scanto"
	"github.com/maxb1906/casse/presse/internal/spooler"
	"github.com/maxb1906/casse/presse/internal/testpage"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/buildinfo"
	"github.com/maxb1906/socle/v2/discovery"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/safety"
	"github.com/maxb1906/socle/v2/winapi"
)

//go:embed frontend
var frontend embed.FS

// Tool renvoie la définition de Presse.
func Tool() *app.Tool {
	fe, _ := fs.Sub(frontend, "frontend")
	return &app.Tool{
		ID: "presse", Suite: "casse", TitleKey: "presse.title", Assets: fe, Width: 1240, Height: 820,
		Commands: []app.Command{
			{Name: "local", Summary: "presse.cmd.local", Usage: "[--no-probe]", Run: cmdLocal},
			{Name: "probe", Summary: "presse.cmd.probe", Usage: "<ip|nom|ipp://…> [--community c1,c2] [--snmp-version 1|2c|3] [--v3-user u --v3-auth SHA256 --v3-auth-pass p --v3-priv AES --v3-priv-pass p] [--check-defaults] [--no-pjl] [--label auto|zpl|epl|off]", Run: cmdProbe},
			{Name: "scan", Summary: "presse.cmd.scan", Usage: "<plage> [--discreet] [--no-mdns] [--no-wsd] [--community c]", Run: cmdScan},
			{Name: "fleet", Summary: "presse.cmd.fleet", Usage: "<plage|ip,ip…> -o releve.csv [--community c]", Run: cmdFleet},
			{Name: "testpage", Summary: "presse.cmd.testpage", Usage: "<ip> [--language auto|ps|pclxl|pcl5|text|zpl|epl] [--via 9100|ipp|lpd] [--queue lp] [--preview]", Run: cmdTestpage},
			{Name: "spooler", Summary: "presse.cmd.spooler", Usage: `[--server \\serveur]`, Run: cmdSpooler},
			{Name: "server-audit", Summary: "presse.cmd.serveraudit", Usage: `[\\serveur]`, Run: cmdServerAudit},
			{Name: "repair", Summary: "presse.cmd.repair", Usage: "purge|restart|isolation|enable-log|cancel-job <file> <id>|delete-queue <file>|delete-port <port>", Run: cmdRepair},
			{Name: "scanto", Summary: "presse.cmd.scanto", Usage: "smb <serveur> | smtp <relais> [--port 25|587|465]", Run: cmdScanTo},
		},
		Methods:  methods(),
		Contract: contract(),
	}
}

// ---------- options SNMP ----------

type snmpArgs struct {
	Communities   string `json:"communities"`
	Version       string `json:"version"`
	User          string `json:"v3_user"`
	Auth          string `json:"v3_auth"`
	AuthPass      string `json:"v3_auth_pass"`
	Priv          string `json:"v3_priv"`
	PrivPass      string `json:"v3_priv_pass"`
	CheckDefaults bool   `json:"check_defaults"`
	NoPJL         bool   `json:"no_pjl"`
	Label         string `json:"label,omitempty"` // auto, zpl, epl, off
	TimeoutMS     int    `json:"timeout_ms"`
	// Ports non standard (banc de test, imprimantes derrière NAT).
	SNMPPort, IPPPort, RawPort int
}

func (a *snmpArgs) bind(f *flag.FlagSet) {
	f.StringVar(&a.Communities, "community", "public", "")
	f.StringVar(&a.Version, "snmp-version", "2c", "")
	f.StringVar(&a.User, "v3-user", "", "")
	f.StringVar(&a.Auth, "v3-auth", "SHA", "")
	f.StringVar(&a.AuthPass, "v3-auth-pass", "", "")
	f.StringVar(&a.Priv, "v3-priv", "AES", "")
	f.StringVar(&a.PrivPass, "v3-priv-pass", "", "")
	f.BoolVar(&a.CheckDefaults, "check-defaults", false, "")
	f.BoolVar(&a.NoPJL, "no-pjl", false, "")
	f.StringVar(&a.Label, "label", "auto", "")
	f.IntVar(&a.TimeoutMS, "timeout", 2000, "")
	f.IntVar(&a.SNMPPort, "snmp-port", 0, "")
	f.IntVar(&a.IPPPort, "ipp-port", 0, "")
	f.IntVar(&a.RawPort, "raw-port", 0, "")
}

func (a snmpArgs) configs() []discovery.SNMPConfig {
	t := time.Duration(a.TimeoutMS) * time.Millisecond
	if t <= 0 {
		t = 2 * time.Second
	}
	if a.Version == "3" {
		return []discovery.SNMPConfig{{Version: "3", User: a.User, AuthProto: a.Auth, AuthPass: a.AuthPass, PrivProto: a.Priv, PrivPass: a.PrivPass, Timeout: t, Retries: 1}}
	}
	var out []discovery.SNMPConfig
	comms := a.Communities
	if strings.TrimSpace(comms) == "" {
		comms = "public"
	}
	for _, c := range strings.Split(comms, ",") {
		if c = strings.TrimSpace(c); c != "" {
			v := a.Version
			if v == "" {
				v = "2c"
			}
			out = append(out, discovery.SNMPConfig{Version: v, Community: c, Timeout: t, Retries: 1})
		}
	}
	return out
}

func (a snmpArgs) options() diag.Options {
	o := diag.DefaultOptions()
	o.SNMP = a.configs()
	o.CheckDefault = a.CheckDefaults
	o.SkipPJL = a.NoPJL
	o.Label = a.Label
	o.SNMPPort, o.IPPPort, o.RawPort = a.SNMPPort, a.IPPPort, a.RawPort
	if a.TimeoutMS > 0 {
		o.Timeout = time.Duration(a.TimeoutMS) * time.Millisecond
	}
	return o
}

// ---------- traitements communs CLI/GUI ----------

func hostOf(target string) string {
	if strings.Contains(target, "://") {
		t := strings.SplitN(strings.SplitN(target, "://", 2)[1], "/", 2)[0]
		if h, _, err := net.SplitHostPort(t); err == nil {
			return h
		}
		return t
	}
	return target
}

// ProbeReport interroge une imprimante et construit le rapport.
func ProbeReport(c *app.Context, target string, o diag.Options) *report.Report {
	r := c.NewReport("presse.report.probe")
	if rest, ok := strings.CutPrefix(target, "ipp://"); ok {
		if _, path, ok := strings.Cut(rest, "/"); ok {
			o.IPPPath = "/" + path
		}
	}
	res := diag.Probe(c, hostOf(target), o)
	for _, f := range diag.Findings(c.L, res) {
		r.Add(f)
	}
	r.AddSection(probeSection(c.L, res))
	addProbeLimits(c, r, res)
	_ = r.SetData(res)
	return r
}

func addProbeLimits(c *app.Context, r *report.Report, res *diag.Result) {
	if res.SNMP != nil {
		for _, ct := range res.SNMP.Counters {
			if ct.Vendor {
				r.AddLimit(c.T("presse.limit.vendormib"))
				break
			}
		}
	}
	if res.SNMP == nil {
		r.AddLimit(c.T("presse.limit.nosnmp"))
	}
}

// LocalReport : files locales → ports → imprimantes (« ce que l'utilisateur voit »).
func LocalReport(c *app.Context, probe bool) (*report.Report, *spooler.Snapshot) {
	r := c.NewReport("presse.report.local")
	snap := spooler.Collect("")
	spooler.CheckPorts(c, snap, 1500*time.Millisecond)
	for _, f := range spooler.Analyze(c.L, snap) {
		r.Add(f)
	}
	for _, s := range spoolerSections(c.L, snap) {
		r.AddSection(s)
	}
	if len(snap.CollectErrors) > 0 {
		for k, v := range snap.CollectErrors {
			r.AddLimit(c.T("presse.limit.collect", k, v))
		}
	}
	if !snap.Elevated {
		r.AddLimit(c.T("presse.limit.noadmin"))
	}
	if probe {
		seen := map[string]bool{}
		o := diag.DefaultOptions()
		o.CheckV1 = false
		for _, p := range snap.Ports {
			if p.Kind != "tcp" || p.Host == "" || seen[p.Host] || (p.Reachable != nil && !*p.Reachable) || len(seen) >= 12 {
				continue
			}
			seen[p.Host] = true
			res := diag.Probe(c, p.Host, o)
			for _, f := range diag.Findings(c.L, res) {
				if f.Severity == report.SevOK && f.Code == "presse.reachable" {
					continue
				}
				r.Add(f)
			}
			r.AddSection(probeSection(c.L, res))
		}
	}
	_ = r.SetData(snap)
	return r, snap
}

// Bilan est utilisé par la console Casse (bilan « poste de travail »).
func Bilan(c *app.Context) *report.Report {
	r, _ := LocalReport(c, true)
	return r
}

func spoolerReport(c *app.Context, server string) (*report.Report, *spooler.Snapshot) {
	r := c.NewReport("presse.report.spooler")
	snap := spooler.Collect(server)
	spooler.CheckPorts(c, snap, 1500*time.Millisecond)
	for _, f := range spooler.Analyze(c.L, snap) {
		r.Add(f)
	}
	for _, s := range spoolerSections(c.L, snap) {
		r.AddSection(s)
	}
	for k, v := range snap.CollectErrors {
		r.AddLimit(c.T("presse.limit.collect", k, v))
	}
	if server != "" {
		r.AddLimit(c.T("presse.limit.remote"))
	}
	_ = r.SetData(snap)
	return r, snap
}

func scanReport(c *app.Context, o discover.Options) (*report.Report, []discover.Device, error) {
	r := c.NewReport("presse.report.scan")
	devs, err := discover.Scan(c, o, func(stage string, done, total int) {
		c.Emit("presse:progress", map[string]any{"stage": stage, "done": done, "total": total})
	})
	if err != nil && len(devs) == 0 {
		return nil, nil, err
	}
	r.AddSection(discoverSection(c.L, devs))
	r.Add(report.Finding{Code: "presse.scan.count", Severity: report.SevInfo, Title: c.T("presse.s.discovery", len(devs)), Subject: o.Targets})
	r.AddLimit(c.T("presse.limit.scan", o.Profile.Rate))
	r.Databases = append(r.Databases, report.Database{Name: "IEEE OUI", Version: discovery.OUIDate()})
	_ = r.SetData(devs)
	return r, devs, nil
}

func fleetResults(c *app.Context, targets string, sa snmpArgs) ([]*diag.Result, error) {
	hosts, err := discovery.ParseTargets(targets)
	if err != nil {
		return nil, err
	}
	o := sa.options()
	o.CheckV1, o.SkipPJL = false, true
	o.Ports = []int{9100, 631, 515}
	if len(hosts) > 16 {
		// Grande plage : découverte d'abord, puis sonde des seules imprimantes.
		devs, err := discover.Scan(c, discover.Options{Targets: targets, Profile: discovery.ProfileNormal, SNMP: o.SNMP}, nil)
		if err != nil && len(devs) == 0 {
			return nil, err
		}
		hosts = hosts[:0]
		for _, d := range devs {
			hosts = append(hosts, d.IP)
		}
	}
	var out []*diag.Result
	for i, h := range hosts {
		c.Emit("presse:progress", map[string]any{"stage": "fleet", "done": i, "total": len(hosts)})
		out = append(out, diag.Probe(c, h, o))
	}
	return out, nil
}

// ---------- page de test ----------

type testpageArgs struct {
	Target   string `json:"target"`
	Language string `json:"language"` // auto, ps, pclxl, pcl5, text
	Via      string `json:"via"`      // 9100, ipp, lpd
	Queue    string `json:"queue"`
	Port     int    `json:"port"`
}

func sourceIP(target string) string {
	conn, err := net.Dial("udp", net.JoinHostPort(hostOf(target), "9"))
	if err != nil {
		return "?"
	}
	defer func() { _ = conn.Close() }()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

func chooseLanguage(c *app.Context, a testpageArgs) testpage.Language {
	if l := testpage.Language(a.Language); l.Valid() {
		return l
	}
	cl := ipp.NewClient(2 * time.Second)
	if pi, err := cl.GetPrinterAttributes(c, hostOf(a.Target)); err == nil {
		has := strings.Join(pi.Formats, " ")
		switch {
		case strings.Contains(has, "postscript"):
			return testpage.PS
		case strings.Contains(has, "PCLXL"):
			return testpage.PCLXL
		case strings.Contains(has, "vnd.hp-PCL"):
			return testpage.PCL5
		}
	}
	return testpage.Text
}

func buildTestpage(c *app.Context, a testpageArgs) (testpage.Language, []byte, testpage.Info, error) {
	if a.Via == "" {
		a.Via = "9100"
	}
	lang := chooseLanguage(c, a)
	host, _ := os.Hostname()
	u := os.Getenv("USERNAME")
	if cu, err := user.Current(); err == nil && u == "" {
		u = cu.Username
	}
	in := testpage.Info{Host: host, User: u, SourceIP: sourceIP(a.Target), Target: a.Target, Protocol: a.Via, Time: time.Now(),
		Version: buildinfo.Version, Title: c.T("presse.testpage.title")}
	data, err := testpage.Generate(lang, in, a.Via != "ipp")
	return lang, data, in, err
}

func sendTestpage(ctx context.Context, a testpageArgs, lang testpage.Language, data []byte) error {
	h := hostOf(a.Target)
	switch a.Via {
	case "", "9100":
		port := a.Port
		if port == 0 {
			port = 9100
		}
		d := net.Dialer{Timeout: 5 * time.Second}
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(h, strconv.Itoa(port)))
		if err != nil {
			return err
		}
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		if _, err := conn.Write(data); err != nil {
			_ = conn.Close()
			return err
		}
		return conn.Close()
	case "lpd":
		q := a.Queue
		if q == "" {
			q = "lp"
		}
		port := a.Port
		if port == 0 {
			port = 515
		}
		return lpd.Send(ctx, net.JoinHostPort(h, strconv.Itoa(port)), q, os.Getenv("USERNAME"), "Presse", data, 10*time.Second)
	case "ipp":
		uri := a.Target
		if !strings.Contains(uri, "://") {
			uri = "ipp://" + h + "/ipp/print"
		}
		_, err := ipp.NewClient(15*time.Second).PrintJob(ctx, uri, "Presse — page de diagnostic", "presse", lang.MimeType(), data)
		return err
	}
	return fmt.Errorf("voie inconnue : %s", a.Via)
}

func testpagePlan(c *app.Context, a testpageArgs) (*safety.Plan, error) {
	lang, data, in, err := buildTestpage(c, a)
	if err != nil {
		return nil, err
	}
	if a.Via == "" {
		a.Via = "9100"
	}
	p := safety.New("presse", c.T("presse.testpage.plan"))
	p.Warnings = append(p.Warnings, c.T("presse.testpage.warn"))
	p.Add(safety.Action{ID: "testpage.print", Description: c.T("presse.testpage.action", strings.ToUpper(string(lang)), a.Via, len(data)),
		Target: a.Target, Simulate: func(context.Context) ([]string, error) {
			return []string{in.Title, "Poste : " + in.Host, "IP source : " + in.SourceIP, "Langage : " + string(lang), "Protocole : " + a.Via}, nil
		}, Run: func(ctx context.Context) error { return sendTestpage(ctx, a, lang, data) }})
	return p, nil
}

// ---------- réparations ----------

func repairPlan(c *app.Context, action string, args []string) (*safety.Plan, error) {
	ops := spooler.NewOps()
	snap := spooler.Collect("")
	bk := spooler.BackupRoot()
	switch action {
	case "purge":
		return spooler.PurgePlan(c.L, snap, ops, bk), nil
	case "restart":
		return spooler.RestartPlan(c.L, ops), nil
	case "isolation":
		return spooler.IsolationPlan(c.L, ops, snap.IsolationHosts), nil
	case "enable-log":
		return spooler.EnableLogPlan(c.L, ops), nil
	case "cancel-job":
		if len(args) < 2 {
			return nil, app.Usagef("cancel-job <file> <id>")
		}
		id, err := strconv.Atoi(args[1])
		if err != nil {
			return nil, app.Usagef("identifiant de travail invalide : %s", args[1])
		}
		for _, j := range snap.Jobs {
			if j.Printer == args[0] && int(j.ID) == id {
				return spooler.CancelJobPlan(c.L, ops, j), nil
			}
		}
		return nil, fmt.Errorf("travail %d introuvable sur %s", id, args[0])
	case "delete-queue":
		if len(args) < 1 {
			return nil, app.Usagef("delete-queue <file>")
		}
		return spooler.DeleteQueuePlan(c.L, ops, snap, args[0], bk), nil
	case "delete-port":
		if len(args) < 1 {
			return nil, app.Usagef("delete-port <port>")
		}
		return spooler.DeletePortPlan(c.L, ops, snap, args[0], bk), nil
	}
	return nil, app.Usagef("action inconnue : %s", action)
}

func runPlan(c *app.Context, p *safety.Plan) (*safety.Result, error) {
	needAdmin := false
	for _, a := range p.Actions {
		needAdmin = needAdmin || a.NeedsAdmin
	}
	res, err := safety.Execute(c, p, c.Confirm, c.Journal)
	if err != nil && needAdmin && !winapi.IsElevated() && !errors.Is(err, safety.ErrRefused) {
		return res, fmt.Errorf("%w : %w", app.ErrNeedAdmin, err)
	}
	return res, err
}

func planReport(c *app.Context, res *safety.Result) *report.Report {
	r := c.NewReport("presse.report.repair")
	if res != nil {
		sev, key := report.SevOK, "presse.repair.ok"
		if res.Failed > 0 {
			sev, key = report.SevProblem, "presse.repair.failed"
		}
		if !res.Accepted {
			sev, key = report.SevInfo, "safety.refused"
		}
		r.Add(report.Finding{Code: "presse.repair", Severity: sev, Title: c.T(key) + " — " + res.Summary.Title})
	}
	return r
}

// ---------- commandes CLI ----------

func cmdLocal(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("local", flag.ContinueOnError)
	noProbe := f.Bool("no-probe", false, "")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	r, _ := LocalReport(c, !*noProbe)
	return r, nil
}

func cmdProbe(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("probe", flag.ContinueOnError)
	var sa snmpArgs
	sa.bind(f)
	pos, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, app.Usagef("une cible attendue")
	}
	return ProbeReport(c, pos[0], sa.options()), nil
}

func cmdScan(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("scan", flag.ContinueOnError)
	var sa snmpArgs
	sa.bind(f)
	discreet := f.Bool("discreet", false, "")
	noMDNS := f.Bool("no-mdns", false, "")
	noWSD := f.Bool("no-wsd", false, "")
	pos, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, app.Usagef("une plage explicite est obligatoire (ex. 10.1.2.0/24)")
	}
	o := discover.Options{Targets: pos[0], Profile: discovery.ProfileNormal, SNMP: sa.configs(), MDNS: !*noMDNS, WSD: !*noWSD}
	if *discreet {
		o.Profile = discovery.ProfileDiscreet
	}
	r, _, err := scanReport(c, o)
	return r, err
}

func cmdFleet(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("fleet", flag.ContinueOnError)
	var sa snmpArgs
	sa.bind(f)
	out := f.String("o", "", "")
	pos, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, app.Usagef("une plage ou une liste d'IP est obligatoire")
	}
	res, err := fleetResults(c, pos[0], sa)
	if err != nil {
		return nil, err
	}
	rows, tf, terr := fleetRows(c, res)
	p := *out
	if p == "" {
		p = fleet.FileName(time.Now())
	}
	fh, err := os.Create(p)
	if err != nil {
		return nil, err
	}
	if err := fleet.WriteCSV(fh, c.L, rows); err != nil {
		_ = fh.Close()
		return nil, err
	}
	if err := fh.Close(); err != nil {
		return nil, err
	}
	r := c.NewReport("presse.report.fleet")
	r.Add(report.Finding{Code: "presse.fleet.written", Severity: report.SevOK, Title: c.T("presse.fleet.written", len(rows), p)})
	costFindings(c, r, rows, tf, terr)
	_ = r.SetData(rows)
	return r, nil
}

// fleetRows construit le relevé avec le coût par page (barème
// presse-data/couts.yaml, sinon barème générique).
func fleetRows(c *app.Context, res []*diag.Result) ([]fleet.Row, fleet.Tariff, error) {
	tf, err := fleet.LoadTariff(datadir.Resolve("presse", app.DataDir))
	if err != nil {
		tf = fleet.DefaultTariff()
	}
	return fleet.RowsWithCost(c.L, res, &tf), tf, err
}

// costFindings : barème illisible, ou imprimantes chiffrées au défaut.
func costFindings(c *app.Context, r *report.Report, rows []fleet.Row, tf fleet.Tariff, terr error) {
	if terr != nil {
		r.Add(report.Finding{Code: "presse.cost.tariff", Severity: report.SevWarning, Title: c.T("presse.f.cost.tariff", terr.Error())})
	}
	var est []string
	for _, row := range rows {
		if row.Cost != nil && row.Cost.Basis != "tariff" {
			est = append(est, row.IP)
		}
	}
	if len(est) > 0 {
		f := report.Finding{Code: "presse.cost.unknown", Severity: report.SevInfo, Title: c.T("presse.f.cost.unknown", len(est), strings.Join(est, ", ")),
			Remediation: c.T("presse.f.cost.unknown.fix", filepath.Join(datadir.Resolve("presse", app.DataDir), fleet.TariffFile))}
		r.Add(f)
	}
	r.AddLimit(c.T("presse.limit.cost", tf.Currency))
}

func cmdTestpage(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("testpage", flag.ContinueOnError)
	var a testpageArgs
	f.StringVar(&a.Language, "language", "auto", "")
	f.StringVar(&a.Via, "via", "9100", "")
	f.StringVar(&a.Queue, "queue", "lp", "")
	f.IntVar(&a.Port, "port", 0, "")
	preview := f.String("preview", "", "")
	pos, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, app.Usagef("une imprimante cible est obligatoire")
	}
	a.Target = pos[0]
	if *preview != "" {
		_, data, _, err := buildTestpage(c, a)
		if err != nil {
			return nil, err
		}
		return nil, os.WriteFile(*preview, data, 0o600)
	}
	p, err := testpagePlan(c, a)
	if err != nil {
		return nil, err
	}
	res, err := safety.Execute(c, p, c.Confirm, c.Journal)
	if err != nil {
		return nil, err
	}
	return planReport(c, res), nil
}

func cmdSpooler(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("spooler", flag.ContinueOnError)
	server := f.String("server", "", "")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	r, _ := spoolerReport(c, *server)
	return r, nil
}

func cmdServerAudit(c *app.Context, args []string) (*report.Report, error) {
	pos, err := app.ParseFlags(flag.NewFlagSet("server-audit", flag.ContinueOnError), args)
	if err != nil {
		return nil, err
	}
	if len(pos) > 1 {
		return nil, app.Usagef(`server-audit [\\serveur]`)
	}
	server := ""
	if len(pos) == 1 {
		server = pos[0]
	}
	return serverAuditReport(c, server), nil
}

// serverAuditReport : contrôles du spouleur + contrôles propres au serveur
// d'impression + tableau des files partagées. Lecture seule.
func serverAuditReport(c *app.Context, server string) *report.Report {
	r, snap := spoolerReport(c, server)
	r.Title = c.T("presse.report.serveraudit")
	for _, f := range spooler.ServerAudit(c.L, snap) {
		r.Add(f)
	}
	r.AddSection(sharedSection(c.L, snap))
	return r
}

func cmdRepair(c *app.Context, args []string) (*report.Report, error) {
	if len(args) == 0 {
		return nil, app.Usagef("action de réparation manquante")
	}
	p, err := repairPlan(c, args[0], args[1:])
	if err != nil {
		return nil, err
	}
	res, err := runPlan(c, p)
	if err != nil {
		return planReport(c, res), err
	}
	return planReport(c, res), nil
}

func cmdScanTo(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("scanto", flag.ContinueOnError)
	port := f.Int("port", 0, "")
	pos, err := app.ParseFlags(f, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 2 {
		return nil, app.Usagef("smb <serveur> | smtp <relais>")
	}
	return scanToReport(c, pos[0], pos[1], *port)
}

func scanToReport(c *app.Context, kind, host string, port int) (*report.Report, error) {
	r := c.NewReport("presse.report.scanto")
	switch kind {
	case "smb":
		i := scanto.ProbeSMB(c, host, port, 4*time.Second)
		var local *scanto.LocalSMB
		if isLocalHost(host) {
			l := scanto.CollectLocalSMB()
			local = &l
		}
		for _, f := range scanto.SMBFindings(c.L, i, local) {
			r.Add(f)
		}
		_ = r.SetData(map[string]any{"smb": i, "local": local})
	case "smtp":
		i := scanto.ProbeSMTP(c, host, port, 6*time.Second, nil)
		for _, f := range scanto.SMTPFindings(c.L, i) {
			r.Add(f)
		}
		r.AddSection(report.Section{ID: "smtp", Title: "SMTP", KV: clean([][2]string{{"TLS", i.TLSVersion}, {l(c, "presse.s.status"), i.Error},
			{"Extensions", strings.Join(i.Extensions, ", ")}, {"Certificat", i.CertSubject}, {"SHA-256", i.CertSHA256}})})
		r.AddLimit(c.T("presse.limit.smtpauth"))
		_ = r.SetData(i)
	default:
		return nil, app.Usagef("type inconnu : %s (smb ou smtp)", kind)
	}
	return r, nil
}

func l(c *app.Context, k string) string { return c.T(k) }

func isLocalHost(h string) bool {
	hn, _ := os.Hostname()
	if strings.EqualFold(h, hn) || h == "localhost" || h == "127.0.0.1" || h == "." {
		return true
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.String() == h {
			return true
		}
	}
	return false
}

// ---------- méthodes GUI ----------

func methods() map[string]app.Method {
	return map[string]app.Method{
		"subnets": func(c *app.Context, _ json.RawMessage) (any, error) { return discovery.LocalSubnets(), nil },
		"local": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Probe bool `json:"probe"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			r, snap := LocalReport(c, x.Probe)
			c.FinishReport(r)
			return map[string]any{"report": r, "snapshot": snap}, nil
		},
		"probe": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Target string `json:"target"`
				snmpArgs
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			if strings.TrimSpace(x.Target) == "" {
				return nil, errors.New(c.T("presse.err.target"))
			}
			r := ProbeReport(c, strings.TrimSpace(x.Target), x.options())
			c.FinishReport(r)
			return r, nil
		},
		"scan": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Targets  string `json:"targets"`
				Discreet bool   `json:"discreet"`
				MDNS     bool   `json:"mdns"`
				WSD      bool   `json:"wsd"`
				snmpArgs
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			o := discover.Options{Targets: x.Targets, Profile: discovery.ProfileNormal, SNMP: x.configs(), MDNS: x.MDNS, WSD: x.WSD}
			if x.Discreet {
				o.Profile = discovery.ProfileDiscreet
			}
			r, devs, err := scanReport(c, o)
			if err != nil {
				return nil, err
			}
			c.FinishReport(r)
			return map[string]any{"report": r, "devices": devs}, nil
		},
		"fleet": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Targets string `json:"targets"`
				Path    string `json:"path"`
				snmpArgs
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			res, err := fleetResults(c, x.Targets, x.snmpArgs)
			if err != nil {
				return nil, err
			}
			rows, _, _ := fleetRows(c, res)
			if x.Path == "" && c.Host != nil {
				x.Path, err = c.Host.SaveFile(c.T("presse.fleet.save"), fleet.FileName(time.Now()), []app.FileFilter{{Name: "CSV", Pattern: "*.csv"}})
				if err != nil || x.Path == "" {
					return map[string]any{"rows": rows}, err
				}
			}
			fh, err := os.Create(x.Path)
			if err != nil {
				return nil, err
			}
			defer func() { _ = fh.Close() }()
			if err := fleet.WriteCSV(fh, c.L, rows); err != nil {
				return nil, err
			}
			return map[string]any{"rows": rows, "path": x.Path}, nil
		},
		"testpage": func(c *app.Context, a json.RawMessage) (any, error) {
			var x testpageArgs
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			p, err := testpagePlan(c, x)
			if err != nil {
				return nil, err
			}
			res, err := safety.Execute(c, p, c.Confirm, c.Journal)
			if err != nil && !errors.Is(err, safety.ErrRefused) {
				return nil, err
			}
			return res, nil
		},
		"spooler": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Server string `json:"server"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			r, snap := spoolerReport(c, strings.TrimSpace(x.Server))
			c.FinishReport(r)
			return map[string]any{"report": r, "snapshot": snap}, nil
		},
		"server-audit": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Server string `json:"server"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			r := serverAuditReport(c, strings.TrimSpace(x.Server))
			c.FinishReport(r)
			return map[string]any{"report": r}, nil
		},
		"repair": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Action string   `json:"action"`
				Args   []string `json:"args"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			p, err := repairPlan(c, x.Action, x.Args)
			if err != nil {
				return nil, err
			}
			res, err := runPlan(c, p)
			if err != nil && !errors.Is(err, safety.ErrRefused) {
				return res, err
			}
			return res, nil
		},
		"scanto": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Kind string `json:"kind"`
				Host string `json:"host"`
				Port int    `json:"port"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			r, err := scanToReport(c, x.Kind, strings.TrimSpace(x.Host), x.Port)
			if err != nil {
				return nil, err
			}
			c.FinishReport(r)
			return r, nil
		},
	}
}
