// Commande casse : console de la suite Casse.
package main

import (
	"suites/casse/console"
	"suites/shared/app"
	_ "suites/shared/app/wailsgui"
)

func main() { app.Main(console.Tool()) }
