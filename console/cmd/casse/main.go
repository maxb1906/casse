// Commande casse : console de la suite Casse.
package main

import (
	"github.com/maxb1906/casse/console"
	"github.com/maxb1906/socle/v2/app"
	_ "github.com/maxb1906/socle/v2/app/wailsgui"
)

func main() { app.Main(console.Tool()) }
