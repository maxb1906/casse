// Commande feuillet : PDF et bureautique hors ligne (aucune pile réseau).
package main

import (
	"suites/casse/feuillet"
	"suites/shared/app"
	_ "suites/shared/app/edgegui"
)

func main() { app.Main(feuillet.Tool()) }
