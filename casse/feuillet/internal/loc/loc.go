// Package loc enregistre les catalogues FR/NL/EN de Feuillet.
package loc

import (
	"embed"

	"suites/shared/i18n"
)

//go:embed locales/*.json
var fsys embed.FS

func init() { i18n.MustLoad(fsys, "locales", "feuillet") }
