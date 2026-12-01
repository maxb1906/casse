package spooler

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/maxb1906/casse/presse/internal/loc" // catalogues
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
)

// Clés des stratégies lues (HKLM\SOFTWARE\Policies\Microsoft\Windows NT\Printers…).
const (
	PolRestrictDriverInstall = "PointAndPrint\\RestrictDriverInstallationToAdministrators"
	PolNoWarningNoElevation  = "PointAndPrint\\NoWarningNoElevationOnInstall"
	PolUpdatePrompt          = "PointAndPrint\\UpdatePromptSettings"
	PolTrustedServers        = "PointAndPrint\\TrustedServers"
	PolRestricted            = "PointAndPrint\\Restricted"
	PolRemoteRPC             = "RegisterSpoolerRemoteRpcEndPoint"
	PolIsolationExec         = "PrintDriverIsolationExecutionPolicy"
	PolIsolationOverride     = "PrintDriverIsolationOverrideCompat"
	PolRPCPrivacy            = "Control\\Print\\RpcAuthnLevelPrivacyEnabled"
)

var copyRe = regexp.MustCompile(`(?i)\((copie|copy|kopie|kopiëren)\s*\d+\)\s*$`)

// Analyze transforme un instantané en constats.
func Analyze(l i18n.Localizer, s *Snapshot) []report.Finding {
	var out []report.Finding
	subj := l.T("presse.spool.subject.local")
	if s.Target != "" {
		subj = s.Target
	}
	add := func(code string, sev report.Severity, key string, e map[string]string, args ...any) *report.Finding {
		f := report.Finding{Code: code, Severity: sev, Title: l.T(key, args...), Subject: subj, Source: "spooler", Evidence: e}
		if d := l.T(key + ".detail"); d != key+".detail" {
			f.Detail = d
		}
		if d := l.T(key + ".fix"); d != key+".fix" {
			f.Remediation = d
		}
		out = append(out, *f2p(f))
		return &out[len(out)-1]
	}
	// Service.
	switch {
	case s.Service.StartType == "disabled":
		add("presse.spool.disabled", report.SevCritical, "presse.spool.disabled", nil)
	case s.Service.State != "running" && s.Service.State != "":
		add("presse.spool.stopped", report.SevCritical, "presse.spool.stopped", map[string]string{"state": s.Service.State})
	case s.Service.State == "running":
		add("presse.spool.running", report.SevOK, "presse.spool.running", nil)
	}
	if n := len(s.ServiceCrashes); n > 0 {
		f := add("presse.spool.crashes", report.SevProblem, "presse.spool.crashes", map[string]string{"last": s.ServiceCrashes[0].Time.Format(time.RFC3339)}, n)
		if dlls := ThirdParty(s); len(dlls) > 0 {
			f.Detail += " " + l.T("presse.spool.crashes.thirdparty", strings.Join(dlls, ", "))
		}
	}
	// Composants tiers.
	for _, m := range s.Monitors {
		if !m.Builtin {
			add("presse.spool.monitor.thirdparty", report.SevWarning, "presse.spool.monitor", map[string]string{"dll": m.DLL}, m.Name)
		}
	}
	for _, p := range s.Processors {
		if !p.Builtin {
			add("presse.spool.processor.thirdparty", report.SevWarning, "presse.spool.processor", map[string]string{"dll": p.DLL}, p.Name)
		}
	}
	// Travaux bloqués.
	now := s.CollectedAt
	if now.IsZero() {
		now = time.Now()
	}
	for _, j := range s.Jobs {
		st := Decode(j.Status, JobStatusBits)
		bad := false
		for _, x := range st {
			if x == "error" || x == "paused" || x == "offline" || x == "paper-out" || x == "blocked-devq" || x == "user-intervention" || x == "deleting" {
				bad = true
			}
		}
		age := now.Sub(j.Submitted)
		if bad || (!j.Submitted.IsZero() && age > time.Hour) {
			add("presse.spool.job.stuck", report.SevWarning, "presse.spool.job", map[string]string{"job_id": strconv.Itoa(int(j.ID)),
				"status": strings.Join(st, ","), "submitted": j.Submitted.Format(time.RFC3339), "user": j.User},
				j.Document, j.Printer, strings.Join(st, ", "), int(age.Minutes()))
		}
	}
	// Fichiers orphelins.
	if orphans, size := OrphanSpoolFiles(s); len(orphans) > 0 {
		add("presse.spool.orphans", report.SevWarning, "presse.spool.orphans", map[string]string{"dir": s.SpoolDir, "files": strings.Join(orphans, ",")}, len(orphans), size/1024)
	}
	if s.SpoolDirError != "" {
		f := add("presse.spool.dir.unreadable", report.SevInfo, "presse.spool.dir.unreadable", map[string]string{"error": s.SpoolDirError})
		f.NeedsAdmin = !s.Elevated
	}
	// Files.
	portByName := map[string]Port{}
	for _, p := range s.Ports {
		portByName[strings.ToLower(p.Name)] = p
	}
	usedPorts := map[string]bool{}
	usedDrivers := map[string]bool{}
	sig := map[string][]string{}
	for _, q := range s.Queues {
		usedDrivers[strings.ToLower(q.Driver)] = true
		for _, pn := range strings.Split(q.Port, ",") {
			usedPorts[strings.ToLower(strings.TrimSpace(pn))] = true
		}
		st := Decode(q.Status, QueueStatusBits)
		for _, x := range st {
			switch x {
			case "error", "paper-jam", "paper-out", "offline", "door-open", "no-toner", "user-intervention", "not-available", "server-unknown", "paused":
				add("presse.spool.queue."+x, report.SevWarning, "presse.spool.queue.status", map[string]string{"status": strings.Join(st, ",")}, q.Name, l.T("presse.qstatus."+x))
			}
		}
		if copyRe.MatchString(q.Name) {
			add("presse.spool.queue.copy", report.SevWarning, "presse.spool.queue.copy", map[string]string{"port": q.Port}, q.Name)
		}
		if !q.Network {
			k := strings.ToLower(q.Driver + "|" + q.Port)
			sig[k] = append(sig[k], q.Name)
		}
		p, ok := portByName[strings.ToLower(q.Port)]
		if !q.Network && !ok && q.Port != "" && !strings.Contains(q.Port, ",") {
			add("presse.spool.queue.noport", report.SevProblem, "presse.spool.queue.noport", map[string]string{"port": q.Port}, q.Name, q.Port)
		}
		if ok && p.Kind == "wsd" {
			add("presse.spool.port.wsd", report.SevWarning, "presse.spool.port.wsd", map[string]string{"port": p.Name}, q.Name)
		}
		if ok && p.Reachable != nil && !*p.Reachable {
			add("presse.spool.port.unreachable", report.SevProblem, "presse.spool.port.unreachable", map[string]string{"host": p.Host, "port": strconv.Itoa(p.PortNumber)}, q.Name, p.Host)
		}
		if ok && p.Kind == "tcp" && p.Protocol == "raw" && p.SNMPEnabled && p.Reachable != nil && !*p.Reachable {
			_ = p // l'état « hors ligne » du spouleur dépend alors de SNMP (déjà signalé)
		}
	}
	for _, names := range sig {
		if len(names) > 1 {
			sort.Strings(names)
			add("presse.spool.queue.duplicate", report.SevWarning, "presse.spool.queue.duplicate", nil, strings.Join(names, " / "))
		}
	}
	// Ports orphelins (TCP/IP standard non utilisés).
	for _, p := range s.Ports {
		if (p.Kind == "tcp" || p.Kind == "wsd") && !usedPorts[strings.ToLower(p.Name)] {
			add("presse.spool.port.orphan", report.SevInfo, "presse.spool.port.orphan", map[string]string{"host": p.Host}, p.Name)
		}
	}
	// Pilotes.
	byName := map[string][]Driver{}
	for _, d := range s.Drivers {
		byName[strings.ToLower(d.Name)] = append(byName[strings.ToLower(d.Name)], d)
	}
	for _, d := range s.Drivers {
		if isMicrosoftInbox(d) {
			continue
		}
		if !d.Date.IsZero() && now.Sub(d.Date) > 8*365*24*time.Hour && usedDrivers[strings.ToLower(d.Name)] {
			add("presse.spool.driver.old", report.SevInfo, "presse.spool.driver.old", map[string]string{"date": d.Date.Format("2006-01-02"), "version": d.DriverVer}, d.Name, d.Date.Year())
		}
		if !usedDrivers[strings.ToLower(d.Name)] && d.Environment == env() {
			add("presse.spool.driver.unused", report.SevInfo, "presse.spool.driver.unused", map[string]string{"inf": d.InfPath}, d.Name)
		}
		if d.Isolation == "none" && usedDrivers[strings.ToLower(d.Name)] {
			add("presse.spool.driver.noisolation", report.SevInfo, "presse.spool.driver.noisolation", nil, d.Name)
		}
		if d.Signed == "false" && usedDrivers[strings.ToLower(d.Name)] {
			add("presse.spool.driver.unsigned", report.SevWarning, "presse.spool.driver.unsigned", map[string]string{"provider": d.Provider, "source": "releve"}, d.Name)
		}
	}
	// Pilotes en double : même famille constructeur/modèle avec plusieurs variantes utilisées.
	fam := map[string][]string{}
	for _, d := range s.Drivers {
		if d.Environment != env() || isMicrosoftInbox(d) {
			continue
		}
		f := family(d.Name)
		if f != "" && usedDrivers[strings.ToLower(d.Name)] {
			fam[f] = appendUniq(fam[f], d.Name)
		}
	}
	for _, names := range fam {
		if len(names) > 1 {
			sort.Strings(names)
			add("presse.spool.driver.duplicate", report.SevInfo, "presse.spool.driver.duplicate", nil, strings.Join(names, " / "))
		}
	}
	// Journal Operational.
	if s.OperationalLog != nil && !*s.OperationalLog {
		add("presse.spool.oplog.disabled", report.SevInfo, "presse.spool.oplog", nil)
	}
	// Erreurs récentes PrintService.
	errCount := map[int]int{}
	var errSample = map[int]string{}
	for _, e := range s.Events {
		if e.Level == 2 || e.Level == 1 {
			errCount[e.EventID]++
			if _, ok := errSample[e.EventID]; !ok {
				errSample[e.EventID] = firstLine(e.Message)
			}
		}
	}
	for id, n := range errCount {
		add(fmt.Sprintf("presse.spool.event.%d", id), report.SevWarning, "presse.spool.event", map[string]string{"message": errSample[id]}, id, n)
	}
	out = append(out, PolicyFindings(l, s, subj)...)
	return out
}

func f2p(f report.Finding) *report.Finding { return &f }

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
}

func appendUniq(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

// env renvoie l'environnement de pilotes natif attendu (x64 par défaut).
func env() string { return "Windows x64" }

func isMicrosoftInbox(d Driver) bool {
	p := strings.ToLower(d.Provider)
	n := strings.ToLower(d.Name)
	return p == "microsoft" || strings.HasPrefix(n, "microsoft ") || n == "remote desktop easy print" || strings.Contains(n, "ms publisher")
}

var familyRe = regexp.MustCompile(`(?i)^(hp|kyocera|ricoh|brother|canon|xerox|lexmark|konica minolta|sharp|epson)\b.*?\b([a-z]{0,4}[- ]?\d{3,5}[a-z]{0,3})\b`)

// family : « constructeur + modèle » d'un nom de pilote (« HP LaserJet M404 PCL 6 » → « hp m404 »).
func family(name string) string {
	m := familyRe.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1] + " " + strings.ReplaceAll(m[2], " ", ""))
}

// ThirdParty liste les DLL de moniteurs/processeurs tiers.
func ThirdParty(s *Snapshot) []string {
	var out []string
	for _, m := range s.Monitors {
		if !m.Builtin {
			out = append(out, m.Name+" ("+m.DLL+")")
		}
	}
	for _, p := range s.Processors {
		if !p.Builtin {
			out = append(out, p.Name+" ("+p.DLL+")")
		}
	}
	return out
}

// OrphanSpoolFiles renvoie les fichiers .SPL/.SHD qui ne correspondent à aucun
// travail en cours (taille totale en octets).
func OrphanSpoolFiles(s *Snapshot) ([]string, int64) {
	ids := map[string]bool{}
	for _, j := range s.Jobs {
		ids[fmt.Sprintf("%05d", j.ID)] = true
		ids[strconv.Itoa(int(j.ID))] = true
	}
	var out []string
	var size int64
	for _, f := range s.SpoolFiles {
		ext := strings.ToUpper(filepath.Ext(f.Name))
		if ext != ".SPL" && ext != ".SHD" && ext != ".TMP" {
			continue
		}
		base := strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
		num := strings.TrimLeft(strings.TrimPrefix(strings.ToUpper(base), "FP"), "0")
		if ids[base] || ids[num] || ids[strings.TrimPrefix(base, "FP")] {
			continue
		}
		// Les fichiers récents peuvent appartenir à un travail en cours de création.
		if !s.CollectedAt.IsZero() && s.CollectedAt.Sub(f.ModTime) < 5*time.Minute {
			continue
		}
		out = append(out, f.Name)
		size += f.Size
	}
	return out, size
}

// PolicyFindings audite (en lecture) Point and Print / PrintNightmare.
func PolicyFindings(l i18n.Localizer, s *Snapshot, subj string) []report.Finding {
	var out []report.Finding
	add := func(code string, sev report.Severity, key string, e map[string]string) {
		out = append(out, report.Finding{Code: code, Severity: sev, Title: l.T(key), Detail: l.T(key + ".detail"), Remediation: l.T(key + ".fix"),
			Subject: subj, Source: "policy", Evidence: e})
	}
	val := func(k string) (uint32, bool) { v, ok := s.Policies[k]; return v, ok }
	if v, ok := val(PolRestrictDriverInstall); ok && v == 0 {
		add("presse.pol.restrict.off", report.SevCritical, "presse.pol.restrict.off", map[string]string{PolRestrictDriverInstall: "0"})
	} else {
		add("presse.pol.restrict.on", report.SevInfo, "presse.pol.restrict.on", map[string]string{PolRestrictDriverInstall: map[bool]string{true: "1", false: "absent (1 par défaut depuis KB5005652)"}[ok]})
	}
	if v, ok := val(PolNoWarningNoElevation); ok && v == 1 {
		add("presse.pol.nowarning", report.SevCritical, "presse.pol.nowarning", map[string]string{PolNoWarningNoElevation: "1"})
	}
	if v, ok := val(PolUpdatePrompt); ok && v == 2 {
		add("presse.pol.updateprompt", report.SevCritical, "presse.pol.updateprompt", map[string]string{PolUpdatePrompt: "2"})
	}
	if v, ok := val(PolRPCPrivacy); ok && v == 0 {
		add("presse.pol.rpcprivacy", report.SevWarning, "presse.pol.rpcprivacy", map[string]string{PolRPCPrivacy: "0"})
	}
	if !s.Server {
		shared := false
		for _, q := range s.Queues {
			shared = shared || q.Shared
		}
		if v, ok := val(PolRemoteRPC); (!ok || v != 2) && !shared && s.Service.State == "running" {
			add("presse.pol.remoterpc", report.SevInfo, "presse.pol.remoterpc", nil)
		}
	}
	if v, ok := val(PolIsolationExec); ok && v == 0 {
		add("presse.pol.isolation.off", report.SevWarning, "presse.pol.isolation.off", map[string]string{PolIsolationExec: "0"})
	}
	return out
}
