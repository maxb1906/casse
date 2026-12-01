package pjl

import (
	"context"
	"testing"
	"time"

	"github.com/maxb1906/casse/pkg/testbench"
)

func TestQuery(t *testing.T) {
	r, err := testbench.StartRaw("127.0.0.1:0", map[string]string{
		"@PJL INFO ID":        `"HP LaserJet Pro M404dn"`,
		"@PJL INFO STATUS":    "CODE=42202\r\nDISPLAY=\"Jam in tray 2\"\r\nONLINE=FALSE",
		"@PJL INFO PAGECOUNT": "48213",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	m, err := Query(context.Background(), r.Addr, 2*time.Second, "@PJL INFO ID", "@PJL INFO STATUS", "@PJL INFO PAGECOUNT")
	if err != nil {
		t.Fatal(err)
	}
	if ParseID(m["@PJL INFO ID"]) != "HP LaserJet Pro M404dn" {
		t.Fatalf("%q", m)
	}
	st := ParseStatus(m["@PJL INFO STATUS"])
	if st.Code != 42202 || st.Class != "jam" || st.Online || st.Display != "Jam in tray 2" {
		t.Fatalf("%+v", st)
	}
	if n, ok := ParsePageCount(m["@PJL INFO PAGECOUNT"]); !ok || n != 48213 {
		t.Fatal(n)
	}
}

func TestClassify(t *testing.T) {
	for code, want := range map[int]string{10001: "ready", 10006: "warning", 40021: "intervention", 41300: "paper", 50000: "hardware"} {
		if got := ClassifyCode(code); got != want {
			t.Errorf("%d: %s", code, got)
		}
	}
}
