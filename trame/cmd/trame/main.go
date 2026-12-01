// Commande trame : inspecteur de bus USB, série et périphériques locaux.
package main

import (
	"github.com/maxb1906/casse/pkg/app"
	_ "github.com/maxb1906/casse/pkg/app/wailsgui"
	"github.com/maxb1906/casse/trame"
)

func main() { app.Main(trame.Tool()) }
