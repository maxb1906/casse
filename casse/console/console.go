// Package console est la console de la suite Casse : lanceur des quatre
// outils et bilan « poste de travail » en un clic.
package console

import (
	"embed"
	"io/fs"

	"suites/shared/app"
	"suites/shared/i18n"
)

//go:embed frontend
var frontend embed.FS

//go:embed locales/*.json
var locales embed.FS

func init() { i18n.MustLoad(locales, "locales", "console") }

// Tool renvoie la définition de l'outil.
func Tool() *app.Tool {
	fe, _ := fs.Sub(frontend, "frontend")
	return &app.Tool{
		ID: "casse", Suite: "casse", TitleKey: "console.title",
		Assets: fe, Width: 1200, Height: 800,
		Methods: map[string]app.Method{},
	}
}
