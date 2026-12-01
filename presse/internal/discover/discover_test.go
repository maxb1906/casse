package discover

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/maxb1906/casse/pkg/discovery"
	"github.com/maxb1906/casse/pkg/testbench"
)

func TestScanBench(t *testing.T) {
	recs, err := testbench.LoadSNMPRec("../../../pkg/testbench/testdata/ricoh-imc3000.snmprec")
	if err != nil {
		t.Fatal(err)
	}
	a, err := testbench.StartSNMPAgent("127.0.0.1:0", recs)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	raw, _ := testbench.StartRaw("127.0.0.1:0", nil)
	defer raw.Close()
	o := Options{Targets: "127.0.0.1", Profile: discovery.Profile{Rate: 100, Concurrency: 4, Timeout: 500 * time.Millisecond},
		SNMPPort: a.Port(), Ports: []int{raw.Port()}}
	var stages []string
	devs, err := Scan(context.Background(), o, func(s string, d, t int) { stages = append(stages, s) })
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 || devs[0].Vendor != "Ricoh" || devs[0].Model != "RICOH IM C3000" || devs[0].Serial != "3101R123456" || len(devs[0].Sources) != 2 {
		t.Fatalf("%+v", devs)
	}
	if len(stages) == 0 {
		t.Fatal("pas de progression")
	}
	if _, err := Scan(context.Background(), Options{Targets: "10.0.0.0/8"}, nil); err == nil {
		t.Fatal("plage trop large acceptée")
	}
	if !ipLess("10.0.0.9", "10.0.0.10") || ipLess("10.0.1.1", "10.0.0.200") {
		t.Fatal("tri IP")
	}
	_ = net.IPv4len
}
