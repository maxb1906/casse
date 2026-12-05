package spooler

import (
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
)

// AttrPublished : file publiée dans l'Active Directory (PRINTER_ATTRIBUTE_PUBLISHED).
const AttrPublished = 0x2000

// ServerStats résume un serveur d'impression.
type ServerStats struct {
	Shared      int      `json:"shared"`
	Published   int      `json:"published"`
	V3          []string `json:"v3_queues,omitempty"`
	V4          []string `json:"v4_queues,omitempty"`
	NoARM64     []string `json:"no_arm64_drivers,omitempty"`
	NoX86       []string `json:"no_x86_drivers,omitempty"`
	Unpublished []string `json:"unpublished,omitempty"`
	NoLocation  []string `json:"no_location,omitempty"`
}

// Stats calcule le résumé des files partagées.
func Stats(s *Snapshot) ServerStats {
	var st ServerStats
	envs := map[string]map[string]uint32{} // pilote → environnement → version
	for _, d := range s.Drivers {
		n := strings.ToLower(d.Name)
		if envs[n] == nil {
			envs[n] = map[string]uint32{}
		}
		envs[n][d.Environment] = d.Version
	}
	arm, x86 := map[string]bool{}, map[string]bool{}
	for _, q := range s.Queues {
		if !q.Shared || q.Network {
			continue
		}
		st.Shared++
		if q.Attributes&AttrPublished != 0 {
			st.Published++
		} else {
			st.Unpublished = append(st.Unpublished, q.Name)
		}
		if strings.TrimSpace(q.Location) == "" {
			st.NoLocation = append(st.NoLocation, q.Name)
		}
		e := envs[strings.ToLower(q.Driver)]
		v := e[env()]
		if v == 0 {
			for _, x := range e {
				v = max(v, x)
			}
		}
		switch v {
		case 4:
			st.V4 = append(st.V4, q.Name)
		case 3:
			st.V3 = append(st.V3, q.Name)
			// Les pilotes v4 sont fournis aux clients par la classe ; seuls les v3
			// doivent exister dans l'architecture du client (Point and Print).
			if _, ok := e["Windows ARM64"]; !ok && !arm[q.Driver] {
				arm[q.Driver] = true
				st.NoARM64 = append(st.NoARM64, q.Driver)
			}
			if _, ok := e["Windows NT x86"]; !ok && !x86[q.Driver] {
				x86[q.Driver] = true
				st.NoX86 = append(st.NoX86, q.Driver)
			}
		}
	}
	for _, l := range [][]string{st.V3, st.V4, st.NoARM64, st.NoX86, st.Unpublished, st.NoLocation} {
		sort.Strings(l)
	}
	return st
}

func list(names []string, max int) string {
	if len(names) <= max {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:max], ", ") + " … (+" + strconv.Itoa(len(names)-max) + ")"
}

// ServerAudit ajoute les constats propres à un serveur d'impression (les
// contrôles du spouleur — isolation, Point and Print, ports, pilotes en
// double — viennent d'Analyze).
func ServerAudit(l i18n.Localizer, s *Snapshot) []report.Finding {
	subj := s.Target
	if subj == "" {
		subj = l.T("presse.spool.subject.local")
	}
	var out []report.Finding
	add := func(code string, sev report.Severity, e map[string]string, args ...any) {
		key := "presse.f." + strings.TrimPrefix(code, "presse.")
		f := report.Finding{Code: code, Severity: sev, Title: l.T(key, args...), Subject: subj, Source: "spooler", Evidence: e}
		if d := l.T(key + ".detail"); d != key+".detail" {
			f.Detail = d
		}
		if d := l.T(key + ".fix"); d != key+".fix" {
			f.Remediation = d
		}
		out = append(out, f)
	}
	st := Stats(s)
	if st.Shared == 0 {
		add("presse.server.noshare", report.SevInfo, nil)
		return out
	}
	add("presse.server.summary", report.SevInfo, map[string]string{"v3": strconv.Itoa(len(st.V3)), "v4": strconv.Itoa(len(st.V4))},
		st.Shared, st.Published, len(st.V3), len(st.V4))
	if len(st.V3) > 0 {
		sev := report.SevInfo
		if v, ok := s.Policies[PolRestrictDriverInstall]; !ok || v != 0 {
			sev = report.SevWarning // clients non admins : pilote à préinstaller (KB5005652)
		}
		add("presse.server.v3", sev, map[string]string{"queues": strings.Join(st.V3, ",")}, len(st.V3), list(st.V3, 6))
	}
	if len(st.V3) > 0 && len(st.V4) > 0 {
		add("presse.server.mixed", report.SevInfo, nil)
	}
	if len(st.NoARM64) > 0 {
		add("presse.server.noarm64", report.SevInfo, map[string]string{"drivers": strings.Join(st.NoARM64, ",")}, list(st.NoARM64, 6))
	}
	if len(st.NoX86) > 0 {
		add("presse.server.nox86", report.SevInfo, map[string]string{"drivers": strings.Join(st.NoX86, ",")}, list(st.NoX86, 6))
	}
	if len(st.Unpublished) > 0 {
		add("presse.server.unpublished", report.SevInfo, map[string]string{"queues": strings.Join(st.Unpublished, ",")}, len(st.Unpublished), list(st.Unpublished, 6))
	}
	if len(st.NoLocation) > 0 {
		add("presse.server.nolocation", report.SevInfo, map[string]string{"queues": strings.Join(st.NoLocation, ",")}, len(st.NoLocation), list(st.NoLocation, 6))
	}
	return out
}
