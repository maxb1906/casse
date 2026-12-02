// Commande casse : la console Casse (édition Dépannage du moteur de console
// commun des suites). Sans argument, la fenêtre ; sinon la ligne de commande
// (casse run --profile bilan-poste-travail --target local, casse profiles,
// casse tools, casse launch feuillet…). Codes de sortie : contrat suite v2.
package main

import (
	"github.com/maxb1906/casse/console"
	sconsole "github.com/maxb1906/socle/v2/console"
)

// version est injectée à la compilation (-ldflags "-X main.version=2.0.0").
var version = "dev"

func main() { sconsole.Main(console.Edition(version)) }
