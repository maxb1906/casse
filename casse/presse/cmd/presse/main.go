// Commande presse : diagnostic d'impression et d'imprimantes réseau.
package main

import (
	"suites/casse/presse"
	"suites/shared/app"
	_ "suites/shared/app/wailsgui"
)

func main() { app.Main(presse.Tool()) }
