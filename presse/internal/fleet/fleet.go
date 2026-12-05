// Package fleet produit la « vue parc » : relevé CSV des compteurs et des
// niveaux de consommables, pour les relevés mensuels sans solution MPS.
package fleet

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/casse/presse/internal/diag"
	"github.com/maxb1906/casse/presse/internal/mib"
	"github.com/maxb1906/socle/v2/i18n"
)

// Row est une ligne du relevé.
type Row struct {
	Date      string `json:"date"`
	IP        string `json:"ip"`
	Vendor    string `json:"vendor"`
	Model     string `json:"model"`
	Serial    string `json:"serial"`
	MAC       string `json:"mac"`
	Location  string `json:"location"`
	Status    string `json:"status"`
	Total     string `json:"total"`
	Mono      string `json:"mono"`
	Color     string `json:"color"`
	Supplies  string `json:"supplies"`
	Lowest    string `json:"lowest"`
	Alerts    string `json:"alerts"`
	Reachable bool   `json:"reachable"`
	CostMono  string `json:"cost_mono,omitempty"`
	CostColor string `json:"cost_color,omitempty"`
	CostBasis string `json:"cost_basis,omitempty"`
	Cost      *Cost  `json:"cost,omitempty"`
}

// Rows construit les lignes à partir de sondes.
func Rows(l i18n.Localizer, results []*diag.Result) []Row { return RowsWithCost(l, results, nil) }

// RowsWithCost construit les lignes et, si un barème est donné, le coût par page.
func RowsWithCost(l i18n.Localizer, results []*diag.Result, t *Tariff) []Row {
	var out []Row
	for _, r := range results {
		vendor, model, serial := r.Identity()
		row := Row{Date: r.ProbedAt.Local().Format("2006-01-02 15:04"), IP: r.Target, Vendor: vendor, Model: model, Serial: serial,
			Reachable: r.Alive || r.SNMP != nil}
		if r.ARP != nil {
			row.MAC = r.ARP.MAC
		}
		total := int64(-1)
		if p := r.SNMP; p != nil {
			if p.MAC != "" {
				row.MAC = p.MAC
			}
			row.Location = p.Location
			row.Status = p.PrinterStatus
			if len(p.Errors) > 0 {
				row.Status += " (" + strings.Join(p.Errors, ",") + ")"
			}
			total = p.LifeCount
			if mono, color, ok := mib.ColorTotals(p.Counters); ok {
				row.Mono, row.Color = strconv.FormatInt(mono, 10), strconv.FormatInt(color, 10)
			}
			var parts []string
			lowest := 101
			lowestName := ""
			for _, s := range p.Supplies {
				parts = append(parts, diag.SupplyLabel(s)+"="+diag.LevelText(l, s.Level))
				if s.Class == "consumed" && s.Level.Percent != nil && *s.Level.Percent < lowest {
					lowest, lowestName = *s.Level.Percent, diag.SupplyLabel(s)
				}
			}
			row.Supplies = strings.Join(parts, " | ")
			if lowestName != "" {
				row.Lowest = fmt.Sprintf("%s %d %%", lowestName, lowest)
			}
			var al []string
			for _, a := range p.Alerts {
				if a.Severity == "critical" || a.Severity == "warning" {
					al = append(al, a.Description)
				}
			}
			row.Alerts = strings.Join(al, " | ")
			if t != nil {
				if c, ok := PerPage(p, *t); ok {
					row.Cost = &c
					row.CostMono = Money(c.Mono, l.Lang)
					if c.Color > 0 {
						row.CostColor = Money(c.Color, l.Lang)
					}
					row.CostBasis = l.T("presse.cost.basis." + c.Basis)
				}
			}
		} else if r.IPP != nil {
			row.Status = r.IPP.State
			var parts []string
			for _, m := range r.IPP.Markers {
				lv := l.T("presse.level.unknown")
				switch {
				case m.Level >= 0:
					lv = strconv.Itoa(m.Level) + " %"
				case m.Level == -3:
					lv = l.T("presse.level.some")
				}
				parts = append(parts, m.Name+"="+lv)
			}
			row.Supplies = strings.Join(parts, " | ")
		}
		if total < 0 && r.PJL != nil && r.PJL.PageCount >= 0 {
			total = r.PJL.PageCount
		}
		if total >= 0 {
			row.Total = strconv.FormatInt(total, 10)
		}
		out = append(out, row)
	}
	return out
}

// Header renvoie l'en-tête localisé.
func Header(l i18n.Localizer) []string {
	keys := []string{"date", "ip", "vendor", "model", "serial", "mac", "location", "status", "total", "mono", "color", "supplies", "lowest", "alerts", "cost_mono", "cost_color", "cost_basis"}
	h := make([]string, len(keys))
	for i, k := range keys {
		h[i] = l.T("presse.fleet.col." + k)
	}
	return h
}

// WriteCSV écrit le relevé : séparateur « ; » et BOM UTF-8 (ouverture
// directe dans Excel en configuration régionale FR/BE).
func WriteCSV(w io.Writer, l i18n.Localizer, rows []Row) error {
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	cw.UseCRLF = true
	if err := cw.Write(Header(l)); err != nil {
		return err
	}
	for _, r := range rows {
		if err := cw.Write([]string{r.Date, r.IP, r.Vendor, r.Model, r.Serial, r.MAC, r.Location, r.Status, r.Total, r.Mono, r.Color, r.Supplies, r.Lowest, r.Alerts, r.CostMono, r.CostColor, r.CostBasis}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// FileName propose un nom de fichier daté.
func FileName(t time.Time) string { return "releve-parc-" + t.Format("2006-01") + ".csv" }
