package mire

import (
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/suite"
)

// contract décrit l'interface machine de Mire (contrat suite v2) : bilan des
// écrans (EDID, mode affiché, DPI, TDR), en lecture seule.
func contract() *app.Contract {
	return &app.Contract{Domain: "ecrans", Scope: suite.ScopeMachine, Profiles: []app.Profile{{
		Profile: suite.Profile{ID: "bilan",
			Label: suite.T3("Écrans et pilote graphique", "Schermen en grafisch stuurprogramma", "Displays and graphics driver"),
			Admin: suite.AdminNo, DurationS: 20,
			Footprint: suite.T3("Lecture seule (EDID, configuration d'affichage, journaux d'événements).", "Alleen lezen (EDID, schermconfiguratie, gebeurtenislogboeken).", "Read-only (EDID, display configuration, event logs).")},
		Run: func(c *app.Context, _ *suite.Request) (*report.Report, error) { return Bilan(c), nil },
	}}}
}
