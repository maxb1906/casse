package fleet

import (
	"testing"

	"github.com/maxb1906/casse/presse/internal/mib"
)

func sup(desc, typ, colorant, unit string, max int) mib.Supply {
	return mib.Supply{Description: desc, Class: "consumed", Type: typ, Colorant: colorant, Unit: unit, Level: mib.Level{Max: max}}
}

func TestPerPage(t *testing.T) {
	color := &mib.Printer{Supplies: []mib.Supply{
		sup("Black Cartridge HP W2030X", "tonerCartridge", "black", "impressions", 7500),
		sup("Cyan Cartridge HP W2031X", "tonerCartridge", "cyan", "impressions", 6000),
		sup("Magenta Cartridge HP W2033X", "tonerCartridge", "magenta", "impressions", 6000),
		sup("Yellow Cartridge HP W2032X", "tonerCartridge", "yellow", "impressions", 6000),
		sup("Imaging Drum", "opc", "", "impressions", 50000),
		{Description: "Waste toner", Class: "receptacle", Type: "wasteToner"},
	}}
	// Barème générique : noir 90/7500 (capacité SNMP), couleurs 100/6000 ; tambour ignoré.
	c, ok := PerPage(color, DefaultTariff())
	if !ok || c.Mono != 0.012 || c.Color != 0.062 || c.Basis != "generic" || c.Unknown != 4 {
		t.Fatalf("%+v", c)
	}
	tf, err := ParseTariff([]byte(`
devise: EUR
references:
  - motif: W2030X
    prix: 150
    rendement: 7500
  - motif: "W203[123]X"
    prix: 180
  - motif: drum
    prix: 100
    rendement: 50000
`))
	if err != nil {
		t.Fatal(err)
	}
	c, ok = PerPage(color, tf)
	// noir 150/7500 = 0,02 ; couleurs 3 × 180/6000 = 0,09 ; tambour 0,002.
	if !ok || c.Mono != 0.022 || c.Color != 0.112 || c.Basis != "tariff" || c.Unknown != 0 {
		t.Fatalf("%+v", c)
	}
	mono := &mib.Printer{Supplies: []mib.Supply{sup("Toner Cartridge", "toner", "", "percent", 100)}}
	c, ok = PerPage(mono, tf)
	if !ok || c.Mono != 0.03 || c.Color != 0 || c.Basis != "generic" {
		t.Fatalf("%+v", c)
	}
	if _, ok := PerPage(&mib.Printer{}, tf); ok {
		t.Fatal("imprimante sans consommable chiffrée")
	}
	if _, err := ParseTariff([]byte("references:\n  - motif: \"(\"\n    prix: 1\n")); err == nil {
		t.Fatal("motif invalide accepté")
	}
	if Money(0.0123, "fr") != "0,0123" || Money(0.0123, "en") != "0.0123" {
		t.Fatal(Money(0.0123, "fr"))
	}
}
