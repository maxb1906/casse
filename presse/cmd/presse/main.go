// Commande presse : diagnostic d'impression et d'imprimantes réseau.
package main

import (
	"github.com/maxb1906/casse/presse"
	"github.com/maxb1906/socle/v2/app"
	_ "github.com/maxb1906/socle/v2/app/wailsgui"
)

func main() { app.Main(presse.Tool()) }
