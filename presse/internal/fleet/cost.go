package fleet

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/maxb1906/casse/presse/internal/mib"
)

// TariffFile est le nom du barème dans presse-data/.
const TariffFile = "couts.yaml"

// Price est un prix de consommable et son rendement (pages à 5 %).
type Price struct {
	Pattern string  `yaml:"motif,omitempty"` // regex (casse ignorée) sur la description SNMP
	Price   float64 `yaml:"prix"`
	Yield   int64   `yaml:"rendement,omitempty"` // 0 = capacité SNMP si en pages
	re      *regexp.Regexp
}

// Tariff est le barème : références précises puis valeurs par défaut.
type Tariff struct {
	Currency   string  `yaml:"devise"`
	Black      Price   `yaml:"noir"`
	Color      Price   `yaml:"couleur"` // par couleur (cyan, magenta, jaune)
	References []Price `yaml:"references"`
	Generic    bool    `yaml:"-"` // barème générique intégré (aucun fichier)
}

// DefaultTariff : barème générique (ordre de grandeur bureautique laser).
func DefaultTariff() Tariff {
	return Tariff{Currency: "EUR", Black: Price{Price: 90, Yield: 3000}, Color: Price{Price: 100, Yield: 2300}, Generic: true}
}

// ParseTariff lit un barème YAML ; les valeurs absentes reprennent le défaut.
func ParseTariff(b []byte) (Tariff, error) {
	t := DefaultTariff()
	t.Generic = false
	if err := yaml.Unmarshal(b, &t); err != nil {
		return t, err
	}
	d := DefaultTariff()
	if t.Black.Price <= 0 || t.Black.Yield <= 0 {
		t.Black = d.Black
	}
	if t.Color.Price <= 0 || t.Color.Yield <= 0 {
		t.Color = d.Color
	}
	for i := range t.References {
		r := &t.References[i]
		re, err := regexp.Compile("(?i)" + r.Pattern)
		if err != nil || r.Pattern == "" {
			return t, fmt.Errorf("référence %d : motif invalide %q", i+1, r.Pattern)
		}
		if r.Price <= 0 {
			return t, fmt.Errorf("référence %q : prix manquant", r.Pattern)
		}
		r.re = re
	}
	return t, nil
}

// LoadTariff lit dir/couts.yaml ; barème générique si le fichier manque.
func LoadTariff(dir string) (Tariff, error) {
	b, err := os.ReadFile(dir + string(os.PathSeparator) + TariffFile)
	if os.IsNotExist(err) {
		return DefaultTariff(), nil
	}
	if err != nil {
		return DefaultTariff(), err
	}
	return ParseTariff(b)
}

// Cost est le coût par page d'une imprimante.
type Cost struct {
	Mono    float64 `json:"mono"`
	Color   float64 `json:"color,omitempty"` // 0 : imprimante monochrome
	Basis   string  `json:"basis"`           // tariff, mixed, generic
	Unknown int     `json:"unknown"`         // consommables chiffrés au défaut
}

var (
	reBlack = regexp.MustCompile(`(?i)\b(black|noir|zwart|schwarz|nero|negro|bk|k)\b`)
	reCMY   = regexp.MustCompile(`(?i)\b(cyan|magenta|yellow|jaune|geel|gelb|giallo|amarillo)\b`)
	marking = map[string]bool{"toner": true, "tonerCartridge": true, "ink": true, "inkCartridge": true, "inkRibbon": true, "solidWax": true}
)

func colorOf(s mib.Supply) string {
	txt := s.Colorant + " " + s.Description
	switch {
	case reCMY.MatchString(txt):
		return "color"
	case reBlack.MatchString(txt):
		return "black"
	}
	return ""
}

// PerPage calcule le coût par page à partir des consommables SNMP. Les
// éléments hors marquage (tambour, fixation…) ne sont comptés que s'ils ont
// une référence dans le barème ; ils s'ajoutent au mono et à la couleur.
func PerPage(p *mib.Printer, t Tariff) (Cost, bool) {
	if p == nil {
		return Cost{}, false
	}
	var c Cost
	var black, color, shared float64
	refs, colors, blacks := 0, 0, 0
	for _, s := range p.Supplies {
		if s.Class != "consumed" {
			continue
		}
		var pr *Price
		isRef := false
		for i := range t.References {
			if t.References[i].re != nil && t.References[i].re.MatchString(s.Description) {
				pr = &t.References[i]
				break
			}
		}
		kind := colorOf(s)
		if kind == "" && marking[s.Type] {
			kind = "black" // marquage sans couleur annoncée : monochrome
		}
		if pr == nil {
			if !marking[s.Type] && s.Type != "" && s.Type != "other" && s.Type != "unknown" {
				continue // élément de maintenance non chiffré
			}
			switch kind {
			case "black":
				q := t.Black
				pr = &q
			case "color":
				q := t.Color
				pr = &q
			default:
				continue
			}
			c.Unknown++
		} else {
			refs++
			isRef = true
		}
		// Rendement : celui de la référence, sinon la capacité SNMP en pages,
		// sinon le défaut du barème.
		var yield int64
		if isRef {
			yield = pr.Yield
		}
		if yield <= 0 && (s.Unit == "impressions" || s.Unit == "sheets") && s.Level.Max > 0 {
			yield = int64(s.Level.Max)
		}
		if yield <= 0 {
			yield = t.Black.Yield
			if kind == "color" {
				yield = t.Color.Yield
			}
		}
		pp := pr.Price / float64(yield)
		switch kind {
		case "black":
			black += pp
			blacks++
		case "color":
			color += pp
			colors++
		default:
			shared += pp
		}
	}
	if blacks == 0 {
		return c, false
	}
	c.Mono = round4(black + shared)
	if colors > 0 {
		c.Color = round4(black + color + shared)
	}
	switch {
	case t.Generic || refs == 0:
		c.Basis = "generic"
	case c.Unknown > 0:
		c.Basis = "mixed"
	default:
		c.Basis = "tariff"
	}
	return c, true
}

func round4(f float64) float64 { return math.Round(f*10000) / 10000 }

// Money formate un coût par page (virgule décimale sauf en anglais).
func Money(v float64, lang string) string {
	s := fmt.Sprintf("%.4f", v)
	if lang != "en" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}
