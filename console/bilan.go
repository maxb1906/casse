package console

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/casse/mire"
	"github.com/maxb1906/casse/pkg/app"
	"github.com/maxb1906/casse/pkg/report"
	"github.com/maxb1906/casse/presse"
	"github.com/maxb1906/casse/trame"
)

// Provider produit le bilan d'un outil (en bibliothèque, dans le même processus).
type Provider struct {
	ID    string
	Bilan func(c *app.Context) *report.Report
}

// Providers : Presse (files et imprimantes), Trame (USB, COM), Mire (écrans).
// Feuillet n'en fait pas partie (cadrage §6 : hors bilan de diagnostic).
var Providers = []Provider{
	{"presse", presse.Bilan},
	{"trame", trame.Bilan},
	{"mire", mire.Bilan},
}

// Progress est émis pendant le bilan (événement GUI « casse:progress »).
type Progress struct {
	Tool  string `json:"tool"`
	State string `json:"state"` // running, done, failed
	Worst string `json:"worst,omitempty"`
	Secs  string `json:"secs,omitempty"`
}

// Dossier exécute les bilans en parallèle et les réunit dans un dossier
// d'intervention unique (rapports enfants). Une panne d'un outil n'empêche
// pas les autres de produire leur bilan.
func Dossier(c *app.Context) *report.Report {
	r := c.NewReport("console.report.bilan")
	children := make([]*report.Report, len(Providers))
	var wg sync.WaitGroup
	for i, p := range Providers {
		wg.Add(1)
		go func(i int, p Provider) {
			defer wg.Done()
			start := time.Now()
			c.Emit("casse:progress", Progress{Tool: p.ID, State: "running"})
			child, err := safeBilan(c, p)
			if err != nil {
				child = c.NewReport("console.report.failed")
				child.Tool = p.ID
				child.Add(report.Finding{Code: "casse.bilan.failed", Severity: report.SevCritical, Title: c.T("console.bilan.failed", p.ID), Detail: err.Error()})
				child.Finish()
				c.Emit("casse:progress", Progress{Tool: p.ID, State: "failed"})
			} else {
				child.Tool = p.ID // rapport produit en bibliothèque : l'outil d'origine, pas la console
				c.Emit("casse:progress", Progress{Tool: p.ID, State: "done", Worst: string(child.Worst()), Secs: fmt.Sprintf("%.1f", time.Since(start).Seconds())})
			}
			children[i] = child
		}(i, p)
	}
	wg.Wait()
	r.Children = children
	tbl := report.Table{Columns: []string{c.T("console.col.tool"), c.T("console.col.result"), c.T("console.col.counts")}}
	for _, ch := range children {
		n := ch.Counts()
		tbl.Rows = append(tbl.Rows, []string{ch.Tool + " " + ch.ToolVersion, c.T("sev." + string(ch.Worst())),
			fmt.Sprintf("%d / %d / %d / %d", n[report.SevCritical], n[report.SevProblem], n[report.SevWarning], n[report.SevOK])})
	}
	r.Sections = append(r.Sections, report.Section{ID: "summary", Title: c.T("console.s.summary"), Text: c.T("console.s.summary.help"), Tables: []report.Table{tbl}})
	r.Add(report.Finding{Code: "casse.bilan", Severity: report.SevInfo, Title: c.T("console.bilan.done", len(children))})
	r.Finish()
	return r
}

func safeBilan(c *app.Context, p Provider) (r *report.Report, err error) {
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("panne interne : %v", x)
		}
	}()
	r = p.Bilan(c)
	if r == nil {
		return nil, errors.New("bilan vide")
	}
	r.Finish()
	return r, nil
}

// SaveDossier écrit le dossier en HTML et JSON dans dir, sous des noms
// nouveaux (jamais d'écrasement). Renvoie les chemins créés.
func SaveDossier(r *report.Report, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	host := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, r.Host.Name)
	base := fmt.Sprintf("Dossier Casse - %s - %s", host, r.StartedAt.Local().Format("2006-01-02 1504"))
	for i := 1; i < 1000; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s (%d)", base, i)
		}
		hp, jp := filepath.Join(dir, name+".html"), filepath.Join(dir, name+".json")
		if exists(hp) || exists(jp) {
			continue
		}
		var hb, jb strings.Builder
		if err := r.WriteHTML(&hb); err != nil {
			return nil, err
		}
		if err := r.WriteJSON(&jb); err != nil {
			return nil, err
		}
		if err := createNew(hp, hb.String()); err != nil {
			return nil, err
		}
		if err := createNew(jp, jb.String()); err != nil {
			return []string{hp}, err
		}
		return []string{hp, jp}, nil
	}
	return nil, errors.New("aucun nom libre")
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func createNew(p, data string) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
