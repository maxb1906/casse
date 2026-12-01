package usbids

import (
	"strings"
	"testing"
)

func TestLookup(t *testing.T) {
	d := Load()
	v, p := d.Counts()
	if v < 3000 || p < 15000 || !strings.Contains(d.Version, "Version") {
		t.Fatalf("base incomplète: %d %d %q", v, p, d.Version)
	}
	if !strings.Contains(d.Vendor(0x0403), "Future Technology") || !strings.Contains(d.Product(0x0403, 0x6001), "FT232") {
		t.Fatal("FTDI")
	}
	if !strings.Contains(d.Product(0x067b, 0x2303), "PL2303") {
		t.Fatal("Prolific")
	}
	if d.Class(0x09, 0, 0) != "Hub" || !strings.Contains(d.Class(0x03, 0x01, 0x01), "Keyboard") {
		t.Fatalf("classes: %q %q", d.Class(0x09, 0, 0), d.Class(0x03, 0x01, 0x01))
	}
	if d.Vendor(0xfffe) != "" && d.Product(0xfffe, 0xfffe) != "" {
		t.Fatal("inconnu")
	}
}
