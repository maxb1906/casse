// Commande mire : audit d'écrans, d'affichage et de profils graphiques.
package main

import (
	"github.com/maxb1906/casse/mire"
	"github.com/maxb1906/casse/pkg/app"
	_ "github.com/maxb1906/casse/pkg/app/wailsgui"
)

func main() { app.Main(mire.Tool()) }
