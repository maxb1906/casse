package diag

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/casse/pkg/discovery"
	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
	"github.com/maxb1906/casse/pkg/testbench"
	"github.com/maxb1906/casse/presse/internal/ipp"
)

type bench struct {
	opts Options
	ipp  *ipp.TestServer
}

// startBench lance agent SNMP + serveur IPP + écouteur 9100 sur 127.0.0.1.
func startBench(t *testing.T, snmprec string, withIPP bool, pjlResp map[string]string) *bench {
	t.Helper()
	b := &bench{opts: DefaultOptions()}
	b.opts.Timeout = time.Second
	b.opts.Ports = []int{9100, 631}
	if snmprec != "" {
		recs, err := testbench.LoadSNMPRec("../../../pkg/testbench/testdata/" + snmprec)
		if err != nil {
			t.Fatal(err)
		}
		a, err := testbench.StartSNMPAgent("127.0.0.1:0", recs, "public")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = a.Close() })
		b.opts.SNMPPort = a.Port()
	} else {
		b.opts.SNMPPort = 1 // aucun agent
	}
	if withIPP {
		b.ipp = ipp.NewTestServer("HP LaserJet Pro M404dn")
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := &http.Server{Handler: b.ipp, ReadHeaderTimeout: time.Second}
		go func() { _ = srv.Serve(ln) }()
		t.Cleanup(func() { _ = srv.Close() })
		b.opts.IPPPort = ln.Addr().(*net.TCPAddr).Port
	} else {
		b.opts.IPPPort = 2
	}
	r, err := testbench.StartRaw("127.0.0.1:0", pjlResp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	b.opts.RawPort = r.Port()
	return b
}

func codes(fs []report.Finding) string {
	var c []string
	for _, f := range fs {
		c = append(c, f.Code)
	}
	return strings.Join(c, " ")
}

func TestProbeHPFull(t *testing.T) {
	b := startBench(t, "hp-m404.snmprec", true, map[string]string{
		"@PJL INFO ID": `"HP LaserJet Pro M404dn"`, "@PJL INFO STATUS": "CODE=10006\r\nDISPLAY=\"Toner low\"\r\nONLINE=TRUE",
		"@PJL INFO PAGECOUNT": "48100", "@PJL INFO CONFIG": "IN TRAYS [2 ENUMERATED]"})
	b.ipp.Set("printer-state", ipp.TagEnum, int32(5))
	b.ipp.Set("printer-state-reasons", ipp.TagKeyword, "media-jam-error")
	b.ipp.Set("marker-names", ipp.TagName, "Black Cartridge HP CF259A")
	b.ipp.Set("marker-colors", ipp.TagName, "#000000")
	b.ipp.Set("marker-levels", ipp.TagInteger, int32(60))
	b.ipp.Set("printer-device-id", ipp.TagText, "MFG:HP;MDL:M404;SN:AUTRE999;")
	b.ipp.Jobs = []ipp.Job{{ID: 3, Name: "x", User: "u", State: "held"}}
	r := Probe(context.Background(), "127.0.0.1", b.opts)
	if r.SNMP == nil || r.IPP == nil || r.PJL == nil {
		t.Fatalf("sources manquantes: snmp=%v ipp=%q pjl=%q", r.SNMP != nil, r.IPPError, r.PJLError)
	}
	if r.PJL.PageCount != 48100 || r.PJL.Status.Code != 10006 {
		t.Fatalf("pjl %+v", r.PJL)
	}
	l := i18n.For("fr")
	fs := Findings(l, r)
	c := codes(fs)
	for _, want := range []string{"presse.reachable", "presse.state.lowToner", "presse.supply.low", "presse.alert.jam",
		"presse.ipp.stopped", "presse.ipp.reason.media-jam", "presse.ipp.jobs.held", "presse.pjl.status.warning",
		"presse.mismatch.supply", "presse.mismatch.serial", "presse.mismatch.counter", "presse.sec.community.public",
		"presse.sec.snmpv1", "presse.sec.firmware.old"} {
		if !strings.Contains(" "+c+" ", " "+want+" ") {
			t.Errorf("constat manquant %s\n%s", want, c)
		}
	}
	for _, f := range fs {
		if strings.HasPrefix(f.Title, "presse.") || strings.Contains(f.Title, "%!") {
			t.Errorf("titre non traduit: %q (%s)", f.Title, f.Code)
		}
	}
	// Mismatch état : SNMP dit erreur lowToner, IPP stopped → pas d'incohérence.
	if strings.Contains(c, "presse.mismatch.state") {
		t.Error("incohérence d'état à tort")
	}
	if v, m, s := r.Identity(); v != "HP" || m == "" || s != "PHBQK12345" {
		t.Fatal(v, m, s)
	}
}

func TestProbeIPPOnlyAndUnreachable(t *testing.T) {
	b := startBench(t, "", true, nil)
	b.opts.SkipPJL = true
	r := Probe(context.Background(), "127.0.0.1", b.opts)
	if r.SNMP != nil || r.IPP == nil {
		t.Fatal("IPP seul")
	}
	c := codes(Findings(i18n.For("nl"), r))
	if !strings.Contains(c, "presse.snmp.none") || strings.Contains(c, "presse.sec.community") {
		t.Fatal(c)
	}
	// Cible injoignable (port fermé, aucun agent).
	o := DefaultOptions()
	o.Timeout, o.Ports, o.SNMPPort = 300*time.Millisecond, []int{9100}, 3
	o.RawPort = freePort(t)
	r = Probe(context.Background(), "127.0.0.1", o)
	// 127.0.0.1 refuse activement → vivant mais aucun port d'impression.
	fs := Findings(i18n.For("en"), r)
	if !strings.Contains(codes(fs), "presse.reachable") && !strings.Contains(codes(fs), "presse.unreachable") {
		t.Fatal(codes(fs))
	}
	r2 := &Result{Target: "10.255.255.1"}
	if f := Findings(i18n.For("fr"), r2); len(f) != 1 || f[0].Code != "presse.unreachable" || f[0].Remediation == "" {
		t.Fatalf("%+v", f)
	}
}

func TestBrotherAndKyocera(t *testing.T) {
	for file, want := range map[string][]string{
		"brother-hll5100.snmprec": {"presse.device.down", "presse.cover.open", "presse.state.doorOpen", "presse.state.offline"},
		"kyocera-m5526.snmprec":   {"presse.supply.empty", "presse.supply.nongenuine", "presse.supply.unknown", "presse.supply.some"},
	} {
		b := startBench(t, file, false, nil)
		b.opts.SkipPJL = true
		r := Probe(context.Background(), "127.0.0.1", b.opts)
		c := codes(Findings(i18n.For("fr"), r))
		for _, w := range want {
			if !strings.Contains(c, w) {
				t.Errorf("%s : manque %s (%s)", file, w, c)
			}
		}
	}
}

func TestFirmwareDate(t *testing.T) {
	for in, want := range map[string]string{
		"HP ETHERNET,CIDATE 03/02/2023": "2023-03-02", "Brother Firmware Ver.1.22  (19.05.15)": "2019-05-15", "fw 20240611": "2024-06-11"} {
		d, ok := FirmwareDate(in)
		if !ok || d.Format("2006-01-02") != want {
			t.Errorf("%q → %v", in, d)
		}
	}
	if _, ok := FirmwareDate("Ready 1.2.3"); ok {
		t.Error("faux positif")
	}
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return p
}

var _ = discovery.DefaultSNMP
var _ = strconv.Itoa
