// Package benchkit expose le serveur IPP du banc de test aux outils de
// développement (tools/benchd) sans ouvrir les paquets internes de Presse.
package benchkit

import (
	"net/http"

	"github.com/maxb1906/casse/presse/internal/ipp"
)

// JammedHP renvoie un serveur IPP simulant une HP M404 en bourrage, avec un
// travail retenu.
func JammedHP() http.Handler {
	s := ipp.NewTestServer("HP LaserJet Pro M404dn")
	s.Set("printer-state", ipp.TagEnum, int32(5))
	s.Set("printer-state-reasons", ipp.TagKeyword, "media-jam-error", "toner-low-warning")
	s.Set("marker-names", ipp.TagName, "Black Cartridge HP CF259A")
	s.Set("marker-colors", ipp.TagName, "#000000")
	s.Set("marker-levels", ipp.TagInteger, int32(40))
	s.Jobs = []ipp.Job{{ID: 7, Name: "Facture-2026-11.pdf", User: "mpeeters", State: "held", Reasons: []string{"job-hold-until-specified"}}}
	return s
}
