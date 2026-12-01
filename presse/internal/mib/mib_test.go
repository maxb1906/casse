package mib

import (
	"context"
	"testing"
	"time"

	"github.com/maxb1906/casse/pkg/discovery"
	"github.com/maxb1906/casse/pkg/testbench"
)

func collect(t *testing.T, file string) *Printer {
	t.Helper()
	recs, err := testbench.LoadSNMPRec("../../../pkg/testbench/testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	a, err := testbench.StartSNMPAgent("127.0.0.1:0", recs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	c, err := discovery.DialSNMP(context.Background(), "127.0.0.1", discovery.SNMPConfig{Version: "2c", Community: "public", Port: a.Port(), Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p, err := Collect(c)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHP(t *testing.T) {
	p := collect(t, "hp-m404.snmprec")
	if p.Vendor != "HP" || p.Model != "HP LaserJet Pro M404dn" || p.Serial != "PHBQK12345" || p.LifeCount != 48213 {
		t.Fatalf("%+v", p)
	}
	if len(p.Supplies) != 1 || p.Supplies[0].Level.State != "low" || *p.Supplies[0].Level.Percent != 8 || p.Supplies[0].Colorant != "black" {
		t.Fatalf("consommable: %+v", p.Supplies)
	}
	if len(p.Trays) != 2 || p.Trays[0].Level.State != "unknown" || p.Trays[1].Level.State != "some" || p.Trays[1].Level.Percent != nil {
		t.Fatalf("bacs (valeurs spéciales): %+v", p.Trays)
	}
	if len(p.Alerts) != 2 || p.Alerts[1].CodeName != "jam" || p.Alerts[1].Group != "mediaPath" || p.Alerts[1].AgeSeconds != 5400 {
		t.Fatalf("alertes: %+v", p.Alerts)
	}
	if len(p.Errors) != 1 || p.Errors[0] != "lowToner" {
		t.Fatalf("erreurs: %v", p.Errors)
	}
	if p.MAC != "00:11:22:33:44:55" || p.Display[0] != "Black Cartridge Low" {
		t.Fatalf("%s %v", p.MAC, p.Display)
	}
}

func TestKyocera(t *testing.T) {
	p := collect(t, "kyocera-m5526.snmprec")
	byDesc := map[string]Supply{}
	for _, s := range p.Supplies {
		byDesc[s.Description] = s
	}
	if byDesc["TK-5240M"].Level.State != "empty" || !byDesc["Unknown toner (Y)"].NonGenuine || byDesc["Unknown toner (Y)"].Level.State != "unknown" {
		t.Fatalf("%+v", byDesc)
	}
	if w := byDesc["Waste Toner Box"]; w.Class != "receptacle" || w.Level.State != "some" {
		t.Fatalf("réceptacle: %+v", w)
	}
	mono, color, ok := ColorTotals(p.Counters)
	if !ok || mono != 98110 || color != 54230 {
		t.Fatalf("compteurs: %v %v %v %+v", mono, color, ok, p.Counters)
	}
	if p.DeviceStatus != "warning" {
		t.Fatal(p.DeviceStatus)
	}
}

func TestBrother(t *testing.T) {
	p := collect(t, "brother-hll5100.snmprec")
	if !p.Covers[0].Open() || p.DeviceStatus != "down" {
		t.Fatalf("%+v %s", p.Covers, p.DeviceStatus)
	}
	want := map[string]bool{"doorOpen": true, "offline": true}
	for _, e := range p.Errors {
		delete(want, e)
	}
	if len(want) != 0 {
		t.Fatalf("erreurs %v", p.Errors)
	}
	drum := p.Supplies[1]
	if drum.Type != "opc" || drum.Unit != "impressions" || *drum.Level.Percent != 9 {
		t.Fatalf("tambour %+v", drum)
	}
}

func TestRicohCounters(t *testing.T) {
	p := collect(t, "ricoh-imc3000.snmprec")
	mono, color, ok := ColorTotals(p.Counters)
	if !ok || mono != 120000+30000 || color != 60000 {
		t.Fatalf("%v %v %+v", mono, color, p.Counters)
	}
	if len(p.Alerts) != 0 || len(p.Supplies) != 5 {
		t.Fatal("ricoh")
	}
}

func TestHelpers(t *testing.T) {
	if l := NewLevel(0, -2, 15); l.State != "empty" {
		t.Fatal(l)
	}
	if l := NewLevel(50, -2, 15); l.State != "unknown" || l.Percent != nil {
		t.Fatal("pourcentage inventé")
	}
	if got := DecodeErrorState([]byte{0x00, 0x80}); len(got) != 1 || got[0] != "inputTrayMissing" {
		t.Fatal(got)
	}
	for in, want := range map[string]string{"SC542 fuser": "SC542", "Erreur C6000 appel service": "C6000", "49.4C02 error": "49.4C02", "Ready": ""} {
		if got := ServiceCode(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
}
