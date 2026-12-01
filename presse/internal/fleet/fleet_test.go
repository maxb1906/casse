package fleet

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/presse/internal/diag"
	"github.com/maxb1906/casse/presse/internal/mib"
)

func TestCSV(t *testing.T) {
	p := 8
	r := &diag.Result{Target: "10.1.2.30", ProbedAt: time.Now(), Alive: true, SNMP: &mib.Printer{Vendor: "HP", Model: "M404", Serial: "PHB", LifeCount: 48213,
		PrinterStatus: "idle", Supplies: []mib.Supply{{Description: "Black; cartridge", Class: "consumed", Level: mib.Level{Raw: 8, Max: 100, Percent: &p, State: "low"}},
			{Description: "Drum", Class: "consumed", Level: mib.Level{Raw: -3, State: "some"}}},
		Counters: []mib.Counter{{Name: "printer.mono", Value: 100, Vendor: true}, {Name: "printer.color", Value: 50, Vendor: true}}}}
	off := &diag.Result{Target: "10.1.2.31", ProbedAt: time.Now()}
	l := i18n.For("fr")
	var b bytes.Buffer
	if err := WriteCSV(&b, l, Rows(l, []*diag.Result{r, off})); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b.Bytes(), []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("BOM")
	}
	cr := csv.NewReader(bytes.NewReader(b.Bytes()[3:]))
	cr.Comma = ';'
	recs, err := cr.ReadAll()
	if err != nil || len(recs) != 3 {
		t.Fatal(recs, err)
	}
	row := recs[1]
	if row[8] != "48213" || row[9] != "100" || row[10] != "50" || !strings.Contains(row[11], "il en reste") || row[12] != "Black; cartridge 8 %" {
		t.Fatalf("%q", row)
	}
	if recs[0][0] == "presse.fleet.col.date" {
		t.Fatal("en-tête non traduit")
	}
}
