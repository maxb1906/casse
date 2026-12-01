package comdb

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/safety"
)

func TestBitmap(t *testing.T) {
	// COM1, COM3, COM4, COM37 réservés.
	b := Encode([]int{1, 3, 4, 37}, 32)
	if len(b) != 32 || b[0] != 0x0D || b[4] != 0x10 {
		t.Fatalf("% x", b[:6])
	}
	if got := Reserved(b); len(got) != 4 || got[3] != 37 {
		t.Fatal(got)
	}
	if ComNumber("com12") != 12 || ComNumber("LPT1") != 0 {
		t.Fatal("ComNumber")
	}
}

type fake struct {
	removed []string
	written []byte
	rp      bool
}

func (f *fake) RemoveDevice(id string) error    { f.removed = append(f.removed, id); return nil }
func (f *fake) WriteComDB(b []byte) error       { f.written = b; return nil }
func (f *fake) CreateRestorePoint(string) error { f.rp = true; return nil }

func state() *State {
	return &State{Bitmap: Encode([]int{1, 3, 5, 6, 37}, 32), Present: []string{"COM1", "COM3"},
		Phantoms: []Phantom{{InstanceID: `USB\VID_067B&PID_2303\5&1`, Name: "Prolific USB-to-Serial", Class: "Ports", PortName: "COM5"},
			{InstanceID: `USB\VID_0403&PID_6001\A1`, Name: "USB Serial Port", Class: "Ports", PortName: "COM37"}}}
}

func TestAnalyzeAndPlan(t *testing.T) {
	s := state()
	a := Analyze(s)
	if strings.Trim(strings.Join(strings.Fields(strings.Trim(fmtInts(a.Phantom), "[]")), ","), ",") != "5,37" || len(a.Orphan) != 1 || a.Orphan[0] != 6 || a.NextFree != 2 {
		t.Fatalf("%+v", a)
	}
	fs := Findings(i18n.For("fr"), s)
	if fs[0].Code != "trame.comdb.reserved" || !strings.Contains(fs[0].Title, "3 numéro") || fs[0].Severity != "warning" {
		t.Fatalf("%+v", fs[0])
	}
	f := &fake{}
	dir := t.TempDir()
	p := CleanPlan(i18n.For("fr"), s, f, []string{`USB\VID_0403&PID_6001\A1`}, true, dir, true)
	yes := safety.ConfirmFunc(func(context.Context, safety.Summary) (bool, error) { return true, nil })
	res, err := safety.Execute(context.Background(), p, yes, safety.MemoryJournal())
	if err != nil || res.Done != 3 || !f.rp || len(f.removed) != 1 {
		t.Fatal(res, err)
	}
	// COM37 (fantôme choisi) et COM6 (orphelin) libérés ; COM5 (fantôme non choisi) conservé.
	if got := fmtInts(Reserved(f.written)); got != "[1 3 5]" {
		t.Fatal(got)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 2 {
		t.Fatal("sauvegarde .json + .reg absente")
	}
	if !strings.Contains(RegFile([]byte{0x0d, 0x00}), `"ComDB"=hex:0d,00`) {
		t.Fatal(RegFile([]byte{0x0d}))
	}
}

func fmtInts(v []int) string {
	s := "["
	for i, x := range v {
		if i > 0 {
			s += " "
		}
		s += itoa(x)
	}
	return s + "]"
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
