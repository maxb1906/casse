// Commande casse : console de la suite Casse.
package main

import (
	"github.com/maxb1906/casse/console"
	"github.com/maxb1906/casse/pkg/app"
	_ "github.com/maxb1906/casse/pkg/app/wailsgui"
)

func main() { app.Main(console.Tool()) }
