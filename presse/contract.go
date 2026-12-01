package presse

import (
	"github.com/maxb1906/casse/presse/internal/discover"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/discovery"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/suite"
)

// contract décrit l'interface machine de Presse (contrat suite v2) : le bilan
// du poste (files, ports, imprimantes des files) et le bilan d'impression
// complet (bilan + spouleur détaillé + balayage d'une plage si elle est
// donnée). Lecture seule : aucune réparation n'est exécutée en mode suite.
func contract() *app.Contract {
	return &app.Contract{Domain: "impression", Scope: suite.ScopeMachine, Profiles: []app.Profile{
		{
			Profile: suite.Profile{ID: "bilan",
				Label: suite.T3("Impression du poste (files, ports, imprimantes)", "Afdrukken op deze pc (wachtrijen, poorten, printers)", "Workstation printing (queues, ports, printers)"),
				Admin: suite.AdminRecommended, DurationS: 60,
				Footprint: suite.T3("Lecture du spouleur ; requêtes SNMP, IPP et PJL vers les imprimantes des files.", "Spooler lezen; SNMP-, IPP- en PJL-verzoeken naar de printers van de wachtrijen.", "Reads the spooler; SNMP, IPP and PJL queries to the queues' printers.")},
			Run: func(c *app.Context, _ *suite.Request) (*report.Report, error) { return Bilan(c), nil },
		},
		{
			Profile: suite.Profile{ID: "complet",
				Label: suite.T3("Impression complète (spouleur détaillé, imprimantes du réseau)", "Volledig afdrukken (gedetailleerde spooler, netwerkprinters)", "Full printing (detailed spooler, network printers)"),
				Admin: suite.AdminRecommended, DurationS: 180,
				Params:    map[string]any{"plage": ""},
				Footprint: suite.T3("Bilan du poste, analyse du spouleur et, si une plage est donnée, balayage SNMP/mDNS/WSD de cette plage.", "Overzicht van de pc, analyse van de spooler en, als er een bereik is opgegeven, SNMP/mDNS/WSD-scan van dat bereik.", "Workstation summary, spooler analysis and, when a range is given, SNMP/mDNS/WSD sweep of that range.")},
			Run: func(c *app.Context, req *suite.Request) (*report.Report, error) {
				r := Bilan(c)
				sp, _ := spoolerReport(c, "")
				sp.Tool = "presse"
				sp.Finish()
				r.Children = append(r.Children, sp)
				if plage := req.Param("plage", ""); plage != "" {
					sc, _, err := scanReport(c, discover.Options{Targets: plage, Profile: discovery.ProfileNormal, MDNS: true, WSD: true})
					if err != nil {
						r.AddLimit(err.Error())
					}
					if sc != nil {
						sc.Tool = "presse"
						sc.Finish()
						r.Children = append(r.Children, sc)
					}
				}
				return r, nil
			},
		},
	}}
}
