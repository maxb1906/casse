// Package console est l'édition Dépannage (Casse) du moteur de console
// commun des suites (github.com/maxb1906/socle/v2/console) : catalogue,
// profils et marque de Casse. Diagnostic local par défaut (distant
// désactivé, sauf profil « remote: true »).
package console

import (
	"embed"
	"io/fs"

	"github.com/maxb1906/socle/v2/console/edition"
	"github.com/maxb1906/socle/v2/suite"
)

//go:embed profils/*.yaml
var profils embed.FS

// Edition renvoie l'édition Dépannage (Casse) pour la version donnée.
func Edition(version string) *edition.Edition {
	sub, _ := fs.Sub(profils, "profils")
	return &edition.Edition{
		ID: edition.Casse, Name: "Casse", Dir: "Casse",
		Kind:     suite.T4("Dépannage", "Probleemoplossing", "Troubleshooting", "Fehlerbehebung"),
		Subtitle: suite.T4("Suite de dépannage — impression, périphériques, écrans, connectivité, trafic, matériel, lenteurs", "Suite voor probleemoplossing — afdrukken, randapparatuur, schermen, connectiviteit, verkeer, hardware, traagheid", "Troubleshooting suite — printing, peripherals, displays, connectivity, traffic, hardware, slowness", "Fehlerbehebungssuite — Drucken, Peripherie, Bildschirme, Konnektivität, Verkehr, Hardware, Langsamkeit"),
		Accent:   "#2c5d8f",
		Tools:    []string{"presse", "trame", "mire", "loupe", "jalon", "tamis", "rodage", "diapason", "plumier", "poincon", "ragreage", "loquet", "raccord", "lucarne"},
		Profiles: sub,
		Remote:   false,
		Launchers: []edition.Launcher{{
			ID: "feuillet", Tool: "feuillet", Section: "bureautique",
			Label: suite.T4("Feuillet — PDF et bureautique hors ligne", "Feuillet — pdf en kantoordocumenten offline", "Feuillet — offline PDF and office documents", "Feuillet — PDF und Bürodokumente offline"),
			Desc:  suite.T4("Produit autonome, lancé s'il est présent dans outils\\.", "Zelfstandig product, gestart als het in outils\\ staat.", "Standalone product, launched when present in outils\\.", "Eigenständiges Produkt, gestartet, wenn es in outils\\ vorhanden ist."),
		}},
		Version: version,
	}
}
