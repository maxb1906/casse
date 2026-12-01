// Package console est la console de la suite Casse : lanceur des quatre
// outils et bilan « poste de travail » en un clic (cadrage §6).
package console

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"

	"github.com/maxb1906/casse/pkg/app"
	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
)

//go:embed frontend
var frontend embed.FS

//go:embed locales/*.json
var locales embed.FS

func init() { i18n.MustLoad(locales, "locales", "console") }

// Tool renvoie la définition de l'outil.
func Tool() *app.Tool {
	fe, _ := fs.Sub(frontend, "frontend")
	return &app.Tool{
		ID: "casse", Suite: "casse", TitleKey: "console.title",
		Assets: fe, Width: 1200, Height: 820,
		Commands: []app.Command{
			{Name: "bilan", Summary: "console.cmd.bilan", Usage: "[--out dossier]", Run: cmdBilan},
			{Name: "tools", Summary: "console.cmd.tools", Run: cmdTools},
			{Name: "launch", Summary: "console.cmd.launch", Usage: "presse|trame|mire|feuillet [arguments…]", Run: cmdLaunch},
		},
		Methods: methods(),
	}
}

func cmdBilan(c *app.Context, args []string) (*report.Report, error) {
	f := flag.NewFlagSet("bilan", flag.ContinueOnError)
	out := f.String("out", "", "dossier où enregistrer le dossier d'intervention (HTML + JSON)")
	if _, err := app.ParseFlags(f, args); err != nil {
		return nil, err
	}
	r := Dossier(c)
	if *out != "" {
		paths, err := SaveDossier(r, *out)
		if err != nil {
			return r, err
		}
		if !c.Quiet {
			for _, p := range paths {
				fmt.Fprintln(c.Out, p)
			}
		}
	}
	return r, nil
}

func toolsReport(c *app.Context) (*report.Report, []Sibling) {
	r := c.NewReport("console.report.tools")
	sibs := FindSiblings(exeDir())
	tbl := report.Table{Columns: []string{c.T("console.col.tool"), c.T("console.col.version"), c.T("console.col.path"), "SHA-256"}}
	for _, s := range sibs {
		v := s.Version
		if !s.Found {
			v = c.T("console.tool.missing")
			r.Add(report.Finding{Code: "casse.tool.missing", Severity: report.SevWarning, Subject: s.Name, Title: c.T("console.tool.missing.title", s.Name),
				Remediation: c.T("console.tool.missing.fix", s.Path)})
		}
		tbl.Rows = append(tbl.Rows, []string{s.Name, v, s.Path, s.SHA256})
	}
	if len(r.Findings) == 0 {
		r.Add(report.Finding{Code: "casse.tools.ok", Severity: report.SevOK, Title: c.T("console.tools.ok")})
	}
	r.Sections = append(r.Sections, report.Section{ID: "tools", Title: c.T("console.s.tools"), Text: c.T("console.s.tools.help"), Tables: []report.Table{tbl}})
	return r, sibs
}

func cmdTools(c *app.Context, _ []string) (*report.Report, error) {
	r, _ := toolsReport(c)
	return r, nil
}

func cmdLaunch(c *app.Context, args []string) (*report.Report, error) {
	if len(args) == 0 {
		return nil, app.Usagef("%s", c.T("console.err.launch.usage"))
	}
	p, err := Launch(exeDir(), args[0], args[1:]...)
	if errors.Is(err, ErrNotFound) {
		return nil, fmt.Errorf("%s : %s", c.T("console.tool.missing.title", args[0]), p)
	}
	if err != nil {
		return nil, err
	}
	r := c.NewReport("console.report.launch")
	r.Add(report.Finding{Code: "casse.launched", Severity: report.SevOK, Title: c.T("console.launched", p)})
	return r, nil
}

func methods() map[string]app.Method {
	return map[string]app.Method{
		"tools": func(c *app.Context, _ json.RawMessage) (any, error) {
			_, sibs := toolsReport(c)
			return map[string]any{"tools": sibs, "dir": exeDir()}, nil
		},
		"launch": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				ID string `json:"id"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			p, err := Launch(exeDir(), x.ID)
			if errors.Is(err, ErrNotFound) {
				return nil, fmt.Errorf("%s : %s", c.T("console.tool.missing.title", x.ID), p)
			}
			return p, err
		},
		"bilan": func(c *app.Context, _ json.RawMessage) (any, error) {
			r := Dossier(c)
			c.FinishReport(r)
			return map[string]any{"report": r, "ticket": r.Ticket(10)}, nil
		},
		"dossier.save": func(c *app.Context, a json.RawMessage) (any, error) {
			var x struct {
				Report *report.Report `json:"report"`
				Dir    string         `json:"dir"`
			}
			if err := app.Decode(a, &x); err != nil {
				return nil, err
			}
			if x.Report == nil || x.Dir == "" {
				return nil, app.Usagef("%s", c.T("console.err.save"))
			}
			return SaveDossier(x.Report, x.Dir)
		},
	}
}
