package trame

import (
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/report"
	"github.com/maxb1906/socle/v2/suite"
)

// contract décrit l'interface machine de Trame (contrat suite v2) : bilan
// des périphériques USB et des ports série, en lecture seule.
func contract() *app.Contract {
	return &app.Contract{Domain: "peripheriques", Scope: suite.ScopeMachine, Profiles: []app.Profile{{
		Profile: suite.Profile{ID: "bilan",
			Label: suite.T3("Périphériques USB et ports série", "USB-apparaten en seriële poorten", "USB devices and serial ports"),
			Admin: suite.AdminRecommended, DurationS: 30,
			Footprint: suite.T3("Lecture seule de l'arbre USB, des codes problème et de la base ComDB.", "Alleen lezen van de USB-boom, de probleemcodes en de ComDB-databank.", "Read-only access to the USB tree, problem codes and the ComDB database.")},
		Run: func(c *app.Context, _ *suite.Request) (*report.Report, error) { return Bilan(c), nil },
	}}}
}
