// Commande presse : diagnostic d'impression et d'imprimantes réseau.
package main

import (
	"github.com/maxb1906/casse/pkg/app"
	_ "github.com/maxb1906/casse/pkg/app/wailsgui"
	"github.com/maxb1906/casse/presse"
)

func main() { app.Main(presse.Tool()) }
