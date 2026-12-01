// Commande trame : inspecteur de bus USB, série et périphériques locaux.
package main

import (
	"github.com/maxb1906/casse/trame"
	"github.com/maxb1906/socle/v2/app"
	_ "github.com/maxb1906/socle/v2/app/wailsgui"
)

func main() { app.Main(trame.Tool()) }
