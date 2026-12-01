// Commande trame : inspecteur de bus USB, série et périphériques locaux.
package main

import (
	"suites/casse/trame"
	"suites/shared/app"
	_ "suites/shared/app/wailsgui"
)

func main() { app.Main(trame.Tool()) }
