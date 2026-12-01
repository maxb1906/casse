// Commande mire : audit d'écrans, d'affichage et de profils graphiques.
package main

import (
	"suites/casse/mire"
	"suites/shared/app"
	_ "suites/shared/app/wailsgui"
)

func main() { app.Main(mire.Tool()) }
