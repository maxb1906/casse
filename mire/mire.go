// Package mire est l'outil d'audit d'écrans, d'affichage et de profils
// graphiques de la suite Casse (cadrage §5.3).
package mire

import (
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/casse/mire/internal/display"
	"github.com/maxb1906/casse/mire/internal/edid"
	_ "github.com/maxb1906/casse/mire/internal/loc" // catalogues
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/eventlog"
	"github.com/maxb1906/socle/v2/report"
)

//go:embed frontend
var frontend embed.FS

// Tool renvoie la définition de Mire.
func Tool() *app.Tool {
	fe, _ := fs.Sub(frontend, "frontend")
	return &app.Tool{ID: "mire", Suite: "casse", TitleKey: "mire.title", Assets: fe, Width: 1240, Height: 820,
		Commands: []app.Command{
			{Name: "screens", Summary: "mire.cmd.screens", Usage: "", Run: cmdScreens},
			{Name: "edid", Summary: "mire.cmd.edid", Usage: "<fichier .bin | .txt hexadécimal>", Run: cmdEDID},
			{Name: "export-edid", Summary: "mire.cmd.export", Usage: "--out <dossier>", Run: cmdExport},
			{Name: "tdr", Summary: "mire.cmd.tdr", Usage: "", Run: cmdTDR},
		},
		Methods:  methods(),
		Contract: contract(),
	}
}

func collect() *display.State {
	s := display.Collect()
	s.TDRs = display.CollectTDR(eventlog.New(), os.Getenv("SystemRoot"))
	s.Room = display.CollectRoom()
	return s
}

// monitorSection décrit un écran et son EDID.
func monitorSection(l app.Context, m display.Monitor) report.Section {
	c := &l
	kv := [][2]string{{c.T("mire.s.gdi"), m.GDIName}, {c.T("mire.s.connector"), c.T("mire.conn." + m.Connector)},
		{c.T("mire.s.current"), fmt.Sprintf("%dx%d @ %.2f Hz", m.Width, m.Height, m.Refresh)}, {c.T("mire.s.scale"), fmt.Sprintf("%d %% (%d dpi)", m.Scale, m.DPI)},
		{c.T("mire.s.color"), strings.TrimSpace(fmt.Sprintf("%s %d bits", m.ColorEncoding, m.BitsPerColor))},
		{"HDR", fmt.Sprintf("%s / %s", yn(c, m.HDRSupported), yn(c, m.HDREnabled))}}
	if m.GDIName == "EDID" { // EDID décodé hors ligne : pas d'état de sortie
		kv = nil
	}
	if m.HDCP != nil {
		v := c.T("app.unknown")
		if m.HDCP.Determined && m.HDCP.Supported != nil {
			v = yn(c, *m.HDCP.Supported)
		} else if m.HDCP.Error != "" {
			v += " (" + m.HDCP.Error + ")"
		}
		kv = append(kv, [2]string{"HDCP", v})
	}
	s := report.Section{ID: "monitor-" + m.GDIName, Title: m.Label()}
	if e := m.EDID; e != nil {
		date := strconv.Itoa(e.Year)
		if e.Week > 0 {
			date = fmt.Sprintf("%s %d / %d", c.T("mire.s.week"), e.Week, e.Year)
		}
		if e.ModelYear {
			date = c.T("mire.s.modelyear") + " " + date
		}
		serial := e.SerialText
		if serial == "" && e.SerialNumber != 0 {
			serial = strconv.FormatUint(uint64(e.SerialNumber), 10)
		}
		kv = append(kv, [2]string{c.T("mire.s.manufacturer"), e.Manufacturer + " " + Vendor(e.Manufacturer)}, [2]string{c.T("mire.s.model"), fmt.Sprintf("%s (0x%04X)", e.Name, e.ProductCode)},
			[2]string{c.T("mire.s.serial"), serial}, [2]string{c.T("mire.s.made"), date}, [2]string{"EDID", e.Version},
			[2]string{c.T("mire.s.size"), fmt.Sprintf("%d x %d cm (%.1f\")", e.WidthCM, e.HeightCM, e.DiagonalInches())})
		if n, ok := e.Native(); ok {
			kv = append(kv, [2]string{c.T("mire.s.native"), n.String()})
		}
		if e.Interface != "" || e.BitsPerColor > 0 {
			kv = append(kv, [2]string{c.T("mire.s.interface"), strings.TrimSpace(fmt.Sprintf("%s %d bits", e.Interface, e.BitsPerColor))})
		}
		if e.Range != nil {
			kv = append(kv, [2]string{c.T("mire.s.range"), fmt.Sprintf("%d–%d Hz, %d–%d kHz, %d MHz", e.Range.MinVHz, e.Range.MaxVHz, e.Range.MinHKHz, e.Range.MaxHKHz, e.Range.MaxPixClkMHz)})
		}
		kv = append(kv, [2]string{c.T("mire.s.gamut"), fmt.Sprintf("R %.3f,%.3f G %.3f,%.3f B %.3f,%.3f W %.3f,%.3f — %d %% sRGB", e.Red.X, e.Red.Y, e.Green.X, e.Green.Y, e.Blue.X, e.Blue.Y, e.White.X, e.White.Y, GamutCoverageSRGB(e))})
		if e.CTA != nil {
			if h := e.CTA.HDR; h != nil {
				kv = append(kv, [2]string{"HDR (EDID)", fmt.Sprintf("%s — max %.0f cd/m², moy. %.0f cd/m², min %.3f cd/m²", strings.Join(h.EOTFs, ", "), h.MaxLum, h.MaxFALL, h.MinLum)})
			}
			if h := e.CTA.HDMI; h != nil && h.MaxTMDSMHz > 0 {
				kv = append(kv, [2]string{"HDMI", fmt.Sprintf("%s, TMDS max %d MHz", h.PhysicalAddress, h.MaxTMDSMHz)})
			}
			if h := e.CTA.HDMIForum; h != nil {
				kv = append(kv, [2]string{"HDMI 2.x", fmt.Sprintf("TMDS %d MHz, FRL %d Gb/s", h.MaxTMDSRateMHz, h.MaxFRLGbps)})
			}
		}
		t := report.Table{Columns: []string{c.T("mire.s.mode"), c.T("mire.s.source"), c.T("mire.s.clock")}}
		seen := map[string]bool{}
		modes := append([]edid.Timing(nil), e.Timings...)
		sort.SliceStable(modes, func(i, j int) bool {
			if modes[i].HActive*modes[i].VActive != modes[j].HActive*modes[j].VActive {
				return modes[i].HActive*modes[i].VActive > modes[j].HActive*modes[j].VActive
			}
			return modes[i].Refresh > modes[j].Refresh
		})
		for _, tm := range modes {
			k := tm.String()
			if seen[k] {
				continue
			}
			seen[k] = true
			clk := ""
			if tm.PixelClockK > 0 {
				clk = fmt.Sprintf("%.2f MHz", float64(tm.PixelClockK)/1000)
			}
			src := tm.Source
			if tm.Preferred {
				src += " ★"
			}
			t.Rows = append(t.Rows, []string{k, src, clk})
		}
		s.Tables = append(s.Tables, t)
		s.Children = append(s.Children, report.Section{ID: "edid-" + m.GDIName, Title: "EDID (hex)", Text: hexDump(e.Raw)})
	}
	s.KV = cleanKV(kv)
	return s
}

func yn(c *app.Context, b bool) string {
	if b {
		return c.T("app.yes")
	}
	return c.T("app.no")
}

func cleanKV(kv [][2]string) [][2]string {
	var out [][2]string
	for _, p := range kv {
		if strings.TrimSpace(p[1]) != "" {
			out = append(out, p)
		}
	}
	return out
}

func hexDump(b []byte) string {
	var sb strings.Builder
	for i := 0; i < len(b); i += 16 {
		end := min(i+16, len(b))
		fmt.Fprintf(&sb, "%04x  % x\n", i, b[i:end])
	}
	return sb.String()
}

// ScreensReport produit le rapport complet.
func ScreensReport(c *app.Context) (*report.Report, *display.State) {
	r := c.NewReport("mire.report.screens")
	s := collect()
	for _, f := range display.Analyze(c.L, s) {
		r.Add(f)
	}
	for _, f := range display.RoomFindings(c.L, s, s.Room) {
		r.Add(f)
	}
	if len(s.Room.USB) > 0 {
		ut := report.Table{Columns: []string{"VID:PID", c.T("mire.s.device"), "Instance"}}
		for _, d := range s.Room.USB {
			ut.Rows = append(ut.Rows, []string{d.VID + ":" + d.PID, d.Name, d.InstanceID})
		}
		r.AddSection(report.Section{ID: "usb", Title: c.T("mire.s.usb"), Tables: []report.Table{ut}})
	}
	for _, e := range s.Room.RoomErrors {
		r.AddLimit(e)
	}
	for _, m := range s.Monitors {
		r.AddSection(monitorSection(*c, m))
	}
	at := report.Table{Columns: []string{c.T("mire.s.adapter"), c.T("mire.s.provider"), c.T("mire.s.driver"), c.T("mire.s.date"), "Service"}}
	for _, a := range s.Adapters {
		at.Rows = append(at.Rows, []string{a.Name, a.Provider, a.DriverVer, a.DriverDate, a.Service})
	}
	r.AddSection(report.Section{ID: "adapters", Title: c.T("mire.s.adapters"), Tables: []report.Table{at}})
	if len(s.TDRs) > 0 {
		tt := report.Table{Columns: []string{c.T("mire.s.date"), c.T("mire.s.source"), c.T("mire.s.detail")}}
		for _, t := range s.TDRs {
			tt.Rows = append(tt.Rows, []string{t.Time.Local().Format("2006-01-02 15:04:05"), t.Source, t.Detail})
		}
		r.AddSection(report.Section{ID: "tdr", Title: "TDR", Tables: []report.Table{tt}})
	}
	for k, e := range s.Errors {
		r.AddLimit(c.T("mire.limit.collect", k, e))
	}
	r.AddLimit(c.T("mire.limit.hdcp"))
	r.AddLimit(c.T("mire.limit.wmi"))
	_ = r.SetData(s)
	return r, s
}

// Bilan pour la console Casse.
func Bilan(c *app.Context) *report.Report {
	r, _ := ScreensReport(c)
	return r
}

// ParseEDIDInput accepte du binaire ou du texte hexadécimal (« 00 ff ff… »,
// avec ou sans adresses), ou du base64.
func ParseEDIDInput(b []byte) ([]byte, error) {
	if len(b) >= 8 && string(b[:8]) == "\x00\xff\xff\xff\xff\xff\xff\x00" {
		return b, nil
	}
	s := string(b)
	var h strings.Builder
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		if len(f) > 1 && strings.HasSuffix(f[0], ":") {
			f = f[1:] // adresse « 0000: »
		}
		for _, x := range f {
			if _, err := hex.DecodeString(strings.TrimPrefix(x, "0x")); err == nil {
				h.WriteString(strings.TrimPrefix(x, "0x"))
			}
		}
	}
	if raw, err := hex.DecodeString(h.String()); err == nil && len(raw) >= 128 {
		return raw, nil
	}
	if raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s)); err == nil && len(raw) >= 128 {
		return raw, nil
	}
	return nil, errors.New("EDID non reconnu (binaire, hexadécimal ou base64 attendu)")
}

// EDIDReport décode un EDID fourni (fichier, collage).
func EDIDReport(c *app.Context, raw []byte) (*report.Report, error) {
	e, err := edid.Parse(raw)
	if err != nil {
		return nil, err
	}
	r := c.NewReport("mire.report.edid")
	m := display.Monitor{GDIName: "EDID", EDID: e, Connector: "other"}
	if n, ok := e.Native(); ok {
		m.Width, m.Height, m.Refresh = n.HActive, n.VActive, n.Refresh
	}
	for _, f := range display.Analyze(c.L, &display.State{Monitors: []display.Monitor{m}}) {
		if f.Code == "mire.edid.corrupt" || f.Code == "mire.edid.generic" {
			r.Add(f)
		}
	}
	if len(r.Findings) == 0 {
		r.Add(report.Finding{Code: "mire.edid.valid", Severity: report.SevOK, Title: c.T("mire.edid.valid", e.Manufacturer, e.Name)})
	}
	r.AddSection(monitorSection(*c, m))
	_ = r.SetData(e)
	return r, nil
}

func cmdScreens(c *app.Context, _ []string) (*report.Report, error) {
	r, _ := ScreensReport(c)
	return r, nil
}

func cmdEDID(c *app.Context, args []string) (*report.Report, error) {
	if len(args) != 1 {
		return nil, app.Usagef("un fichier EDID est attendu")
	}
	b, err := os.ReadFile(args[0])
	if err != nil {
		return nil, err
	}
	raw, err := ParseEDIDInput(b)
	if err != nil {
		return nil, err
	}
	return EDIDReport(c, raw)
}

func cmdExport(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("export-edid", flag.ContinueOnError)
	out := f.String("out", ".", "")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	s := display.Collect()
	r := c.NewReport("mire.report.screens")
	for _, m := range s.Monitors {
		if m.EDID == nil {
			continue
		}
		name := strings.NewReplacer(`\`, "", ".", "", " ", "_", "/", "_").Replace(m.Label())
		p := filepath.Join(*out, fmt.Sprintf("%s-%s.bin", name, m.EDID.Manufacturer))
		if err := os.WriteFile(p, m.EDID.Raw, 0o644); err != nil {
			return nil, err
		}
		r.Add(report.Finding{Code: "mire.edid.exported", Severity: report.SevOK, Title: c.T("mire.edid.exported", p)})
	}
	return r, nil
}

func cmdTDR(c *app.Context, _ []string) (*report.Report, error) {
	r := c.NewReport("mire.report.screens")
	s := &display.State{Adapters: nil, TDRs: display.CollectTDR(eventlog.New(), os.Getenv("SystemRoot"))}
	for _, f := range display.Analyze(c.L, s) {
		if f.Code == "mire.tdr" {
			r.Add(f)
		}
	}
	if len(r.Findings) == 0 {
		r.Add(report.Finding{Code: "mire.tdr.none", Severity: report.SevOK, Title: c.T("mire.tdr.none")})
	}
	return r, nil
}

func methods() map[string]app.Method {
	return map[string]app.Method{
		"screens": func(c *app.Context, _ json.RawMessage) (any, error) {
			r, s := ScreensReport(c)
			c.FinishReport(r)
			return map[string]any{"report": r, "state": s}, nil
		},
		"edid.decode": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Text string `json:"text"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			raw, err := ParseEDIDInput([]byte(x.Text))
			if err != nil {
				return nil, err
			}
			r, err := EDIDReport(c, raw)
			if err != nil {
				return nil, err
			}
			c.FinishReport(r)
			return r, nil
		},
		"window.move": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct{ X, Y, W, H int }
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			return nil, moveSelfTo(x.X, x.Y, x.W, x.H)
		},
	}
}
