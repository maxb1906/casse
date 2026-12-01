// Package comdb décode la base de réservation des ports COM
// (HKLM\SYSTEM\CurrentControlSet\Control\COM Name Arbiter\ComDB) et les
// périphériques fantômes (non présents) qui gardent leurs ports, puis
// prépare un nettoyage soumis à safety.
package comdb

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
	"github.com/maxb1906/casse/pkg/safety"
	_ "github.com/maxb1906/casse/trame/internal/loc" // catalogues
)

// Phantom est un périphérique installé mais non présent.
type Phantom struct {
	InstanceID string `json:"instance_id"`
	Name       string `json:"name"`
	Class      string `json:"class"`
	PortName   string `json:"port_name,omitempty"`
}

// State est l'état collecté.
type State struct {
	Bitmap   []byte    `json:"bitmap"`
	Present  []string  `json:"present"` // ports COM présents (SERIALCOMM)
	Phantoms []Phantom `json:"phantoms"`
	Elevated bool      `json:"elevated"`
	Error    string    `json:"error,omitempty"`
}

// Reserved décode le bitmap : bit i (octet i/8, bit i%8, poids faible
// d'abord) = COM(i+1) réservé.
func Reserved(bitmap []byte) []int {
	var out []int
	for i := 0; i < len(bitmap)*8; i++ {
		if bitmap[i/8]&(1<<uint(i%8)) != 0 {
			out = append(out, i+1)
		}
	}
	return out
}

// Encode produit un bitmap (de longueur au moins min) à partir des numéros réservés.
func Encode(nums []int, minLen int) []byte {
	n := minLen
	for _, x := range nums {
		if (x+7)/8 > n {
			n = (x + 7) / 8
		}
	}
	b := make([]byte, n)
	for _, x := range nums {
		if x >= 1 {
			b[(x-1)/8] |= 1 << uint((x-1)%8)
		}
	}
	return b
}

// ComNumber extrait le numéro d'un nom « COM12 ».
func ComNumber(s string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "COM"))
	if err != nil {
		return 0
	}
	return n
}

// Analysis classe les réservations.
type Analysis struct {
	Reserved []int `json:"reserved"`
	Present  []int `json:"present"`
	Phantom  []int `json:"phantom"`   // réservés par un fantôme connu
	Orphan   []int `json:"orphan"`    // réservés sans aucun périphérique connu
	Highest  int   `json:"highest"`   // plus grand numéro réservé
	NextFree int   `json:"next_free"` // prochain numéro attribué par Windows
}

// Analyze croise bitmap, ports présents et fantômes.
func Analyze(s *State) Analysis {
	a := Analysis{Reserved: Reserved(s.Bitmap)}
	present := map[int]bool{}
	for _, p := range s.Present {
		if n := ComNumber(p); n > 0 {
			present[n] = true
			a.Present = append(a.Present, n)
		}
	}
	phantom := map[int]bool{}
	for _, p := range s.Phantoms {
		if n := ComNumber(p.PortName); n > 0 {
			phantom[n] = true
		}
	}
	for _, r := range a.Reserved {
		switch {
		case present[r]:
		case phantom[r]:
			a.Phantom = append(a.Phantom, r)
		default:
			a.Orphan = append(a.Orphan, r)
		}
		if r > a.Highest {
			a.Highest = r
		}
	}
	res := map[int]bool{}
	for _, r := range a.Reserved {
		res[r] = true
	}
	for i := 1; ; i++ {
		if !res[i] {
			a.NextFree = i
			break
		}
	}
	sort.Ints(a.Present)
	return a
}

// Findings tire les constats.
func Findings(l i18n.Localizer, s *State) []report.Finding {
	a := Analyze(s)
	var out []report.Finding
	join := func(ns []int) string {
		p := make([]string, len(ns))
		for i, n := range ns {
			p[i] = "COM" + strconv.Itoa(n)
		}
		return strings.Join(p, ", ")
	}
	ev := map[string]string{"reserved": join(a.Reserved), "present": join(a.Present)}
	if len(a.Phantom)+len(a.Orphan) > 0 {
		sev := report.SevInfo
		if a.Highest > 9 {
			sev = report.SevWarning // logiciels anciens limités à COM1–COM9
		}
		out = append(out, report.Finding{Code: "trame.comdb.reserved", Severity: sev, Source: "comdb", Evidence: ev,
			Title: l.T("trame.comdb.reserved", len(a.Phantom)+len(a.Orphan), a.NextFree), Detail: l.T("trame.comdb.reserved.detail"),
			Remediation: l.T("trame.comdb.reserved.fix")})
	}
	serial := 0
	for _, p := range s.Phantoms {
		if p.PortName != "" || strings.EqualFold(p.Class, "Ports") {
			serial++
		}
	}
	if len(s.Phantoms) > 0 {
		out = append(out, report.Finding{Code: "trame.phantoms", Severity: report.SevInfo, Source: "setupapi",
			Title: l.T("trame.phantoms", len(s.Phantoms), serial), Detail: l.T("trame.phantoms.detail")})
	}
	if !s.Elevated {
		out = append(out, report.Finding{Code: "trame.comdb.noadmin", Severity: report.SevInfo, NeedsAdmin: true, Title: l.T("trame.comdb.noadmin")})
	}
	return out
}

// Ops sont les opérations d'écriture (Windows).
type Ops interface {
	RemoveDevice(instanceID string) error
	WriteComDB(bitmap []byte) error
	CreateRestorePoint(desc string) error
}

// CleanPlan prépare le nettoyage : point de restauration proposé,
// sauvegarde JSON + .reg de ComDB, suppression des fantômes choisis,
// libération des réservations correspondantes.
func CleanPlan(l i18n.Localizer, s *State, ops Ops, selected []string, freeOrphans bool, backupDir string, restorePoint bool) *safety.Plan {
	p := safety.New("trame", l.T("trame.comdb.clean"))
	sel := map[string]bool{}
	for _, id := range selected {
		sel[strings.ToUpper(id)] = true
	}
	var targets []Phantom
	for _, ph := range s.Phantoms {
		if sel[strings.ToUpper(ph.InstanceID)] {
			targets = append(targets, ph)
		}
	}
	a := Analyze(s)
	toFree := map[int]bool{}
	for _, ph := range targets {
		if n := ComNumber(ph.PortName); n > 0 {
			toFree[n] = true
		}
	}
	if freeOrphans {
		for _, n := range a.Orphan {
			toFree[n] = true
		}
	}
	if restorePoint {
		p.Add(safety.Action{ID: "restore.point", Description: l.T("trame.comdb.restorepoint"), NeedsAdmin: true,
			Run: func(context.Context) error { return ops.CreateRestorePoint("Casse Trame : nettoyage ports COM") }})
	}
	stamp := time.Now().Format("20060102-150405")
	backup := func(context.Context) ([]string, error) {
		if err := os.MkdirAll(backupDir, 0o700); err != nil {
			return nil, err
		}
		j := filepath.Join(backupDir, "comdb-"+stamp+".json")
		b, _ := json.MarshalIndent(s, "", "  ")
		if err := os.WriteFile(j, b, 0o600); err != nil {
			return nil, err
		}
		r := filepath.Join(backupDir, "comdb-"+stamp+".reg")
		if err := os.WriteFile(r, []byte(RegFile(s.Bitmap)), 0o600); err != nil {
			return []string{j}, err
		}
		return []string{j, r}, nil
	}
	for i, ph := range targets {
		ph := ph
		act := safety.Action{ID: "device.remove", Description: l.T("trame.comdb.remove", ph.Name, ph.PortName), Target: ph.InstanceID,
			Destructive: true, NeedsAdmin: true, Run: func(context.Context) error { return ops.RemoveDevice(ph.InstanceID) }}
		if i == 0 {
			act.Backup = backup
		}
		p.Add(act)
	}
	if len(toFree) > 0 {
		var keep []int
		var freed []string
		for _, r := range a.Reserved {
			if toFree[r] {
				freed = append(freed, "COM"+strconv.Itoa(r))
			} else {
				keep = append(keep, r)
			}
		}
		nb := Encode(keep, len(s.Bitmap))
		act := safety.Action{ID: "comdb.write", Description: l.T("trame.comdb.free", strings.Join(freed, ", ")), Target: `HKLM\SYSTEM\CurrentControlSet\Control\COM Name Arbiter\ComDB`,
			Destructive: true, NeedsAdmin: true,
			Simulate: func(context.Context) ([]string, error) { return freed, nil },
			Run:      func(context.Context) error { return ops.WriteComDB(nb) }}
		if len(targets) == 0 {
			act.Backup = backup
		}
		p.Add(act)
	}
	return p
}

// RegFile produit un fichier .reg restaurant la valeur ComDB d'origine.
func RegFile(bitmap []byte) string {
	h := make([]string, len(bitmap))
	for i, b := range bitmap {
		h[i] = fmt.Sprintf("%02x", b)
	}
	return "Windows Registry Editor Version 5.00\r\n\r\n[HKEY_LOCAL_MACHINE\\SYSTEM\\CurrentControlSet\\Control\\COM Name Arbiter]\r\n\"ComDB\"=hex:" + strings.Join(h, ",") + "\r\n"
}
