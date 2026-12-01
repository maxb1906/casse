package scanner

import (
	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
	_ "github.com/maxb1906/casse/trame/internal/loc" // catalogues
)

// Finding traduit un diagnostic de lecture en constat.
func Finding(l i18n.Localizer, d Diagnosis) report.Finding {
	ev := map[string]string{"reference": d.Reference, "received": Visible(d.Received)}
	f := report.Finding{Source: "scanner", Evidence: ev}
	switch d.Kind {
	case "ok":
		f.Code, f.Severity, f.Title = "trame.scan.ok", report.SevOK, l.T("trame.scan.ok")
	case "layout":
		s, p := Layouts[d.Best.Scanner].Name, Layouts[d.Best.PC].Name
		f.Code, f.Severity, f.Title = "trame.scan.layout", report.SevProblem, l.T("trame.scan.layout", s, p)
		if d.Probable {
			f.Title += " " + l.T("trame.scan.probable")
		}
		f.Detail, f.Remediation = l.T("trame.scan.layout.detail"), l.T("trame.scan.layout.fix", p)
		ev["scanner_layout"], ev["pc_layout"] = d.Best.Scanner, d.Best.PC
	case "capslock":
		f.Code, f.Severity, f.Title, f.Remediation = "trame.scan.capslock", report.SevWarning, l.T("trame.scan.capslock"), l.T("trame.scan.capslock.fix")
	case "extra":
		f.Code, f.Severity, f.Title = "trame.scan.extra", report.SevInfo, l.T("trame.scan.extra", Visible(d.Prefix), Visible(d.Suffix))
		f.Detail = l.T("trame.scan.extra.detail")
	case "dropped":
		f.Code, f.Severity, f.Title = "trame.scan.dropped", report.SevWarning, l.T("trame.scan.dropped", d.Missing)
		f.Detail, f.Remediation = l.T("trame.scan.dropped.detail"), l.T("trame.scan.dropped.fix")
	case "empty":
		f.Code, f.Severity, f.Title, f.Remediation = "trame.scan.empty", report.SevProblem, l.T("trame.scan.empty"), l.T("trame.scan.empty.fix")
	default:
		f.Code, f.Severity, f.Title = "trame.scan.garbled", report.SevProblem, l.T("trame.scan.garbled")
		f.Remediation = l.T("trame.scan.garbled.fix")
	}
	return f
}

// Visible rend les caractères de contrôle visibles.
func Visible(s string) string {
	out := []rune{}
	for _, r := range s {
		switch r {
		case '\r':
			out = append(out, []rune("<CR>")...)
		case '\n':
			out = append(out, []rune("<LF>")...)
		case '\t':
			out = append(out, []rune("<TAB>")...)
		default:
			out = append(out, r)
		}
	}
	return string(out)
}
