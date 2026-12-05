package diag

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/i18n"
)

func fakeZebra(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				b := make([]byte, 64)
				n, _ := c.Read(b)
				switch s := string(b[:n]); {
				case strings.Contains(s, "~HS"):
					_, _ = io.WriteString(c, "\x02030,1,0,0245,000,0,0,0,000,0,0,0\x03\r\n\x02001,0,1,0,0,2,6,0,00000000,1,000\x03\r\n\x021234,0\x03\r\n")
				case strings.Contains(s, "~HI"):
					_, _ = io.WriteString(c, "\x02ZT410-203dpi,V75.20.01Z,8,4096KB\x03\r\n")
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestProbeLabelZPL(t *testing.T) {
	o := DefaultOptions()
	o.Timeout, o.Ports, o.SNMPPort, o.IPPPort = 500*time.Millisecond, []int{9100}, 1, 2
	o.RawPort, o.Label = fakeZebra(t), "zpl"
	r := Probe(context.Background(), "127.0.0.1", o)
	if r.Label == nil || r.Label.Model != "ZT410-203dpi" || r.PJL != nil {
		t.Fatalf("%+v %s", r.Label, r.LabelError)
	}
	c := codes(Findings(i18n.For("fr"), r))
	for _, want := range []string{"presse.label.identity", "presse.label.paper", "presse.label.head"} {
		if !strings.Contains(c, want) {
			t.Errorf("%s absent : %s", want, c)
		}
	}
	if strings.Contains(c, "presse.label.ready") || strings.Contains(c, "presse.label.ribbon") {
		t.Error(c)
	}
	// Sans identification ni forçage : aucune requête ZPL (risque d'impression).
	o.Label = ""
	if r := Probe(context.Background(), "127.0.0.1", o); r.Label != nil || r.LabelError != "" {
		t.Fatalf("sonde ZPL à l'aveugle : %+v", r.Label)
	}
}
