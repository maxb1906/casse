package diag

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "github.com/maxb1906/casse/presse/internal/loc" // catalogues
	"github.com/maxb1906/casse/presse/internal/mib"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
)

// Subject renvoie le libellé « Modèle (IP) ».
func (r *Result) Subject() string {
	_, model, _ := r.Identity()
	if model == "" {
		return r.Target
	}
	return model + " (" + r.Target + ")"
}

func ev(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			m[kv[i]] = kv[i+1]
		}
	}
	return m
}

// errorBitSeverity : sévérité de chaque bit de hrPrinterDetectedErrorState.
var errorBitSeverity = map[string]report.Severity{
	"lowPaper": report.SevWarning, "noPaper": report.SevProblem, "lowToner": report.SevWarning, "noToner": report.SevProblem,
	"doorOpen": report.SevProblem, "jammed": report.SevProblem, "offline": report.SevProblem, "serviceRequested": report.SevProblem,
	"inputTrayMissing": report.SevProblem, "outputTrayMissing": report.SevProblem, "markerSupplyMissing": report.SevProblem,
	"outputNearFull": report.SevWarning, "outputFull": report.SevProblem, "inputTrayEmpty": report.SevWarning,
	"overduePreventMaint": report.SevWarning,
}

// SupplyLabel renvoie un libellé lisible d'un consommable.
func SupplyLabel(s mib.Supply) string {
	l := s.Description
	if s.Colorant != "" && !strings.Contains(strings.ToLower(l), strings.ToLower(s.Colorant)) {
		l += " (" + s.Colorant + ")"
	}
	return l
}

// LevelText rend un niveau de façon honnête.
func LevelText(l i18n.Localizer, lv mib.Level) string {
	return lv.Text(l.T("presse.level.unknown"), l.T("presse.level.some"), l.T("presse.level.other"))
}

// Age rend une ancienneté lisible.
func Age(l i18n.Localizer, sec int64) string {
	if sec < 0 {
		return l.T("app.unknown")
	}
	d := time.Duration(sec) * time.Second
	switch {
	case d < time.Hour:
		return l.T("presse.age.min", int(d.Minutes()))
	case d < 48*time.Hour:
		return l.T("presse.age.hours", int(d.Hours()))
	}
	return l.T("presse.age.days", int(d.Hours()/24))
}

// Findings tire les constats d'une sonde.
func Findings(l i18n.Localizer, r *Result) []report.Finding {
	var out []report.Finding
	subj := r.Subject()
	add := func(code string, sev report.Severity, source string, evidence map[string]string, titleKey string, args ...any) *report.Finding {
		f := report.Finding{Code: code, Severity: sev, Title: l.T(titleKey, args...), Subject: subj, Source: source, Evidence: evidence}
		if d := l.T(titleKey + ".detail"); d != titleKey+".detail" {
			f.Detail = d
		}
		if d := l.T(titleKey + ".fix"); d != titleKey+".fix" {
			f.Remediation = d
		}
		out = append(out, f)
		return &out[len(out)-1]
	}
	if !r.Alive && r.SNMP == nil {
		add("presse.unreachable", report.SevProblem, "tcp", ev("ports", fmt.Sprint(DefaultOptions().Ports)), "presse.f.unreachable")
		return out
	}
	ports := make([]string, len(r.Ports))
	for i, p := range r.Ports {
		ports[i] = strconv.Itoa(p)
	}
	add("presse.reachable", report.SevOK, "tcp", ev("open_ports", strings.Join(ports, ","), "rtt_ms", strconv.FormatInt(r.RTTMillis, 10)), "presse.f.reachable", strings.Join(ports, ", "))
	if len(r.Ports) > 0 && !r.Has(9100) && !r.Has(631) && !r.Has(515) && !r.Has(443) {
		add("presse.noprintport", report.SevWarning, "tcp", nil, "presse.f.noprintport")
	}

	if p := r.SNMP; p != nil {
		out = append(out, snmpFindings(l, r, p, add)...)
	} else {
		add("presse.snmp.none", report.SevInfo, "snmp", ev("error", r.SNMPError), "presse.f.snmp.none")
	}
	if pi := r.IPP; pi != nil {
		switch pi.State {
		case "stopped":
			add("presse.ipp.stopped", report.SevProblem, "ipp", ev("printer-state-reasons", strings.Join(pi.StateReasons, ","), "message", pi.StateMessage), "presse.f.ipp.stopped")
		case "processing":
			add("presse.ipp.processing", report.SevInfo, "ipp", nil, "presse.f.ipp.processing")
		}
		for _, reason := range pi.StateReasons {
			if reason == "none" || reason == "" {
				continue
			}
			var sev report.Severity
			switch {
			case strings.HasSuffix(reason, "-error"):
				sev = report.SevProblem
			case strings.HasSuffix(reason, "-warning"):
				sev = report.SevWarning
			case strings.HasSuffix(reason, "-report"):
				sev = report.SevInfo
			default:
				sev = report.SevWarning
			}
			base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(reason, "-error"), "-warning"), "-report")
			key := "presse.reason." + base
			title := l.T(key)
			if title == key {
				title = l.T("presse.reason.generic", reason)
			}
			out = append(out, report.Finding{Code: "presse.ipp.reason." + base, Severity: sev, Title: title, Subject: subj, Source: "ipp",
				Evidence: ev("printer-state-reasons", reason)})
		}
		held := 0
		for _, j := range r.IPPJobs {
			if j.State == "held" || j.State == "stopped" {
				held++
			}
		}
		if held > 0 {
			add("presse.ipp.jobs.held", report.SevWarning, "ipp", ev("jobs", strconv.Itoa(len(r.IPPJobs))), "presse.f.ipp.jobsheld", held)
		}
		if !pi.AcceptingJobs && pi.State != "" {
			add("presse.ipp.notaccepting", report.SevProblem, "ipp", nil, "presse.f.ipp.notaccepting")
		}
	} else if r.IPPError != "" {
		add("presse.ipp.error", report.SevInfo, "ipp", ev("error", r.IPPError), "presse.f.ipp.error")
	}
	if pj := r.PJL; pj != nil && pj.Status != nil {
		st := pj.Status
		if st.Class != "ready" && st.Code != 0 {
			sev := report.SevWarning
			if st.Class == "jam" || st.Class == "intervention" || st.Class == "hardware" || st.Class == "paper" {
				sev = report.SevProblem
			}
			add("presse.pjl.status."+st.Class, sev, "pjl", ev("code", strconv.Itoa(st.Code), "display", st.Display), "presse.f.pjl.status", st.Code, st.Display)
		}
	}
	labelFindings(r, add)
	out = append(out, crossCheck(l, r)...)
	out = append(out, SecurityFindings(l, r)...)
	return out
}

func snmpFindings(l i18n.Localizer, r *Result, p *mib.Printer, add func(string, report.Severity, string, map[string]string, string, ...any) *report.Finding) []report.Finding {
	var out []report.Finding
	_ = out
	switch p.DeviceStatus {
	case "down":
		add("presse.device.down", report.SevProblem, "snmp", ev("hrDeviceStatus", "down(5)"), "presse.f.device.down")
	case "warning":
		add("presse.device.warning", report.SevWarning, "snmp", ev("hrDeviceStatus", "warning(3)"), "presse.f.device.warning")
	}
	for _, e := range p.Errors {
		add("presse.state."+e, errorBitSeverity[e], "snmp", ev("hrPrinterDetectedErrorState", p.ErrorsRaw), "presse.err."+e)
	}
	if !p.HasPrinterMIB {
		add("presse.snmp.noprintermib", report.SevInfo, "snmp", ev("sysDescr", p.SysDescr), "presse.f.noprintermib")
	}
	okCount := 0
	for _, s := range p.Supplies {
		label, lvl := SupplyLabel(s), LevelText(l, s.Level)
		e := ev("oid", fmt.Sprintf("1.3.6.1.2.1.43.11.1.1.9.1.%d", s.Index), "level", strconv.Itoa(s.Level.Raw), "max", strconv.Itoa(s.Level.Max), "type", s.Type, "unit", s.Unit)
		switch s.Level.State {
		case "empty":
			add("presse.supply.empty", report.SevProblem, "snmp", e, "presse.f.supply.empty", label)
		case "low":
			add("presse.supply.low", report.SevWarning, "snmp", e, "presse.f.supply.low", label, lvl)
		case "full":
			add("presse.supply.full", report.SevProblem, "snmp", e, "presse.f.supply.full", label)
		case "almost-full":
			add("presse.supply.almostfull", report.SevWarning, "snmp", e, "presse.f.supply.almostfull", label, lvl)
		case "unknown", "other":
			add("presse.supply.unknown", report.SevInfo, "snmp", e, "presse.f.supply.unknown", label)
		case "some":
			add("presse.supply.some", report.SevInfo, "snmp", e, "presse.f.supply.some", label)
		default:
			okCount++
		}
		if s.NonGenuine {
			add("presse.supply.nongenuine", report.SevWarning, "snmp", ev("description", s.Description), "presse.f.supply.nongenuine", label)
		}
	}
	if okCount > 0 {
		add("presse.supply.ok", report.SevOK, "snmp", nil, "presse.f.supply.ok", okCount)
	}
	for _, c := range p.Covers {
		if c.Open() {
			add("presse.cover.open", report.SevProblem, "snmp", ev("cover", c.Description, "status", c.Status), "presse.f.cover.open", c.Description)
		}
	}
	for _, t := range p.Trays {
		if t.Level.State == "empty" {
			add("presse.tray.empty", report.SevWarning, "snmp", ev("tray", t.Name), "presse.f.tray.empty", t.Name)
		}
	}
	for _, a := range p.Alerts {
		if a.Code == 503 || a.Code == 507 || a.Code == 4 || a.Code == 6 { // mise sous tension, prête, capot fermé
			continue
		}
		sev := report.SevWarning
		if a.Severity == "critical" {
			sev = report.SevProblem
		}
		if a.Severity == "warningBinaryChangeEvent" {
			sev = report.SevInfo
		}
		f := add("presse.alert."+a.CodeName, sev, "snmp", ev("code", strconv.Itoa(a.Code), "group", a.Group, "severity", a.Severity,
			"description", a.Description, "time_ticks", strconv.FormatInt(a.TimeTicks, 10)), "presse.f.alert", a.Description, alertCodeText(l, a.CodeName), Age(l, a.AgeSeconds))
		if strings.HasPrefix(f.Title, "presse.") {
			f.Title = a.Description
		}
		if a.ServiceCode != "" {
			add("presse.alert.servicecode", report.SevProblem, "snmp", ev("service_code", a.ServiceCode, "description", a.Description), "presse.f.servicecode", a.ServiceCode)
		}
	}
	if len(p.Display) > 0 {
		add("presse.display", report.SevInfo, "snmp", ev("prtConsoleDisplayBufferText", strings.Join(p.Display, " | ")), "presse.f.display", strings.Join(p.Display, " | "))
	}
	return nil
}

// crossCheck signale les incohérences entre sources.
func crossCheck(l i18n.Localizer, r *Result) []report.Finding {
	var out []report.Finding
	subj := r.Subject()
	if r.SNMP != nil && r.IPP != nil {
		// État général.
		snmpBad := r.SNMP.DeviceStatus == "down" || len(r.SNMP.Errors) > 0
		ippBad := r.IPP.State == "stopped"
		if snmpBad != ippBad && r.IPP.State != "" {
			out = append(out, report.Finding{Code: "presse.mismatch.state", Severity: report.SevWarning, Subject: subj, Source: "snmp+ipp",
				Title: l.T("presse.f.mismatch.state"), Detail: l.T("presse.f.mismatch.state.detail"),
				Evidence: ev("snmp_device_status", r.SNMP.DeviceStatus, "snmp_errors", strings.Join(r.SNMP.Errors, ","), "ipp_state", r.IPP.State,
					"ipp_reasons", strings.Join(r.IPP.StateReasons, ","))})
		}
		// Niveaux de consommables par couleur.
		for _, m := range r.IPP.Markers {
			for _, s := range r.SNMP.Supplies {
				if s.Class != "consumed" || s.Level.Percent == nil || m.Level < 0 {
					continue
				}
				if !sameColor(s, m.Color, m.Name) {
					continue
				}
				diff := *s.Level.Percent - m.Level
				if diff < 0 {
					diff = -diff
				}
				if diff > 15 || (*s.Level.Percent == 0) != (m.Level == 0) {
					out = append(out, report.Finding{Code: "presse.mismatch.supply", Severity: report.SevWarning, Subject: subj, Source: "snmp+ipp",
						Title:  l.T("presse.f.mismatch.supply", SupplyLabel(s), *s.Level.Percent, m.Level),
						Detail: l.T("presse.f.mismatch.supply.detail"), Evidence: ev("snmp_percent", strconv.Itoa(*s.Level.Percent), "ipp_level", strconv.Itoa(m.Level))})
				}
			}
		}
		if a, b := strings.TrimSpace(r.SNMP.Serial), strings.TrimSpace(r.IPP.Serial); a != "" && b != "" && !strings.EqualFold(a, b) {
			out = append(out, report.Finding{Code: "presse.mismatch.serial", Severity: report.SevWarning, Subject: subj, Source: "snmp+ipp",
				Title: l.T("presse.f.mismatch.serial"), Evidence: ev("snmp", a, "ipp", b)})
		}
	}
	if r.SNMP != nil && r.PJL != nil && r.PJL.PageCount > 0 && r.SNMP.LifeCount > 0 {
		d := r.SNMP.LifeCount - r.PJL.PageCount
		if d < 0 {
			d = -d
		}
		if d > 50 {
			out = append(out, report.Finding{Code: "presse.mismatch.counter", Severity: report.SevInfo, Subject: subj, Source: "snmp+pjl",
				Title: l.T("presse.f.mismatch.counter"), Detail: l.T("presse.f.mismatch.counter.detail"),
				Evidence: ev("snmp_life_count", strconv.FormatInt(r.SNMP.LifeCount, 10), "pjl_pagecount", strconv.FormatInt(r.PJL.PageCount, 10))})
		}
	}
	return out
}

var colorWords = map[string][]string{
	"black": {"black", "noir", "zwart", "#000000", "k)", "(k", "bk"}, "cyan": {"cyan", "#00ffff", "c)"},
	"magenta": {"magenta", "#ff00ff", "m)"}, "yellow": {"yellow", "jaune", "geel", "#ffff00", "y)"},
}

func sameColor(s mib.Supply, ippColor, ippName string) bool {
	want := strings.ToLower(s.Colorant)
	if want == "" {
		want = strings.ToLower(s.Description)
	}
	for c, words := range colorWords {
		if !strings.Contains(want, c) && !containsAny(want, words) {
			continue
		}
		return containsAny(strings.ToLower(ippColor+" "+ippName), append(words, c))
	}
	return false
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

var fwDateRes = []*regexp.Regexp{
	regexp.MustCompile(`CIDATE (\d{2})/(\d{2})/(\d{4})`),        // HP : MM/JJ/AAAA
	regexp.MustCompile(`\((\d{2})\.(\d{2})\.(\d{2})\)`),         // Brother : (AA.MM.JJ)
	regexp.MustCompile(`\b(20\d{2})(\d{2})(\d{2})\b`),           // AAAAMMJJ
	regexp.MustCompile(`\b(20\d{2})[-/.](\d{2})[-/.](\d{2})\b`), // AAAA-MM-JJ
}

// FirmwareDate extrait une date de firmware déclarée (sysDescr, IPP).
func FirmwareDate(texts ...string) (time.Time, bool) {
	for _, t := range texts {
		for i, re := range fwDateRes {
			m := re.FindStringSubmatch(t)
			if m == nil {
				continue
			}
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			c, _ := strconv.Atoi(m[3])
			var y, mo, d int
			switch i {
			case 0:
				y, mo, d = c, a, b
			case 1:
				y, mo, d = 2000+a, b, c
			default:
				y, mo, d = a, b, c
			}
			if mo >= 1 && mo <= 12 && d >= 1 && d <= 31 && y >= 1995 && y <= 2100 {
				return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC), true
			}
		}
	}
	return time.Time{}, false
}

// SecurityFindings : constats de sécurité en lecture seule (aucune force brute).
func SecurityFindings(l i18n.Localizer, r *Result) []report.Finding {
	var out []report.Finding
	subj := r.Subject()
	add := func(code string, sev report.Severity, key string, e map[string]string, args ...any) {
		out = append(out, report.Finding{Code: code, Severity: sev, Subject: subj, Source: "security", Evidence: e,
			Title: l.T(key, args...), Detail: l.T(key + ".detail"), Remediation: l.T(key + ".fix")})
	}
	for _, c := range r.Defaults {
		add("presse.sec.community."+c, report.SevWarning, "presse.sec.community", ev("community", c), c)
	}
	if r.SNMPv1 != nil && *r.SNMPv1 {
		add("presse.sec.snmpv1", report.SevWarning, "presse.sec.snmpv1", nil)
	}
	if r.Web != nil && r.Web.HTTP && !r.Web.RedirectHTTPS {
		add("presse.sec.http", report.SevWarning, "presse.sec.http", ev("server", r.Web.Server, "https", strconv.FormatBool(r.Web.HTTPS)))
	}
	if r.Has(23) {
		add("presse.sec.telnet", report.SevWarning, "presse.sec.telnet", nil)
	}
	if r.Has(21) {
		add("presse.sec.ftp", report.SevInfo, "presse.sec.ftp", nil)
	}
	var texts []string
	if r.SNMP != nil {
		texts = append(texts, r.SNMP.SysDescr)
	}
	if r.IPP != nil {
		texts = append(texts, r.IPP.Firmware...)
	}
	if d, ok := FirmwareDate(texts...); ok {
		age := time.Since(d)
		if age > 3*365*24*time.Hour {
			add("presse.sec.firmware.old", report.SevWarning, "presse.sec.firmware", ev("firmware_date", d.Format("2006-01-02")), d.Format("2006-01-02"), int(age.Hours()/24/365))
		}
	}
	if r.IPP != nil && r.IPP.TLS && r.IPP.CertSelfSigned {
		add("presse.sec.ipps.selfsigned", report.SevInfo, "presse.sec.selfsigned", nil)
	}
	return out
}

func alertCodeText(l i18n.Localizer, name string) string {
	k := "presse.alertcode." + name
	if t := l.T(k); t != k {
		return t
	}
	return name
}

// labelFindings : état des imprimantes d'étiquettes (ZPL ~HS, EPL UQ).
func labelFindings(r *Result, add func(string, report.Severity, string, map[string]string, string, ...any) *report.Finding) {
	if r.LabelError != "" {
		add("presse.label.noanswer", report.SevInfo, "label", ev("error", r.LabelError), "presse.f.label.noanswer")
		return
	}
	st := r.Label
	if st == nil {
		return
	}
	src := st.Language
	e := ev("model", st.Model, "firmware", st.Firmware, "raw", st.Raw)
	add("presse.label.identity", report.SevInfo, src, e, "presse.f.label.identity", strings.ToUpper(st.Language), st.Model, st.Firmware)
	if st.Language != "zpl" {
		add("presse.label.nostatus", report.SevInfo, src, nil, "presse.f.label.nostatus")
		return
	}
	ok := true
	check := func(cond bool, code string, sev report.Severity) {
		if cond {
			ok = false
			add(code, sev, src, e, "presse.f."+strings.TrimPrefix(code, "presse."))
		}
	}
	check(st.PaperOut, "presse.label.paper", report.SevProblem)
	check(st.RibbonOut, "presse.label.ribbon", report.SevProblem)
	check(st.HeadUp, "presse.label.head", report.SevProblem)
	check(st.HeadTooHot, "presse.label.hot", report.SevWarning)
	check(st.Paused, "presse.label.paused", report.SevWarning)
	check(st.BufferFull, "presse.label.buffer", report.SevWarning)
	if ok {
		add("presse.label.ready", report.SevOK, src, e, "presse.f.label.ready")
	}
}
