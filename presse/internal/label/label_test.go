package label

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

const (
	hsOK    = "\x02030,0,0,0245,000,0,0,0,000,0,0,0\x03\r\n\x02001,0,0,0,1,2,6,0,00000000,1,000\x03\r\n\x021234,0\x03\r\n"
	hsAlarm = "\x02030,1,1,0245,003,0,0,0,000,0,0,1\x03\r\n\x02001,0,1,1,0,2,6,0,00000000,1,000\x03\r\n\x021234,0\x03\r\n"
	hi      = "\x02ZD421-300dpi,V84.20.18Z,12,8192KB\x03\r\n"
)

func TestParseHS(t *testing.T) {
	st, err := ParseHS(hsOK)
	if err != nil || st.PaperOut || st.Paused || st.HeadUp || st.RibbonOut || !st.ThermalDirect {
		t.Fatalf("%+v %v", st, err)
	}
	st, err = ParseHS(hsAlarm)
	if err != nil || !st.PaperOut || !st.Paused || !st.HeadUp || !st.RibbonOut || st.LabelsQueued != 3 || !st.HeadTooHot {
		t.Fatalf("%+v %v", st, err)
	}
	ParseHI(hi, &st)
	if st.Model != "ZD421-300dpi" || st.Firmware != "V84.20.18Z" || st.DPM != 12 {
		t.Fatalf("%+v", st)
	}
	if _, err := ParseHS("garbage"); err == nil {
		t.Fatal("réponse illisible acceptée")
	}
}

func TestParseUQ(t *testing.T) {
	st, err := ParseUQ("\r\nUKQ1935HLU     V4.70.1A\r\nS4 D10 R000,000 ZT UN\r\nI8,A,001 rY JF WY\r\n")
	if err != nil || st.Model != "UKQ1935HLU" || st.Firmware != "V4.70.1A" || st.Language != "epl" {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestLooksLanguage(t *testing.T) {
	for _, c := range []struct {
		name, lang string
		label      bool
	}{
		{"ZDesigner ZD421-300dpi ZPL", "zpl", true},
		{"Zebra GK420d", "zpl", true},
		{"ZDesigner LP 2844", "epl", true},
		{"DYMO LabelWriter 450", "", true},
		{"Brother QL-820NWB", "", true},
		{"HP LaserJet Pro M404dn", "", false},
		{"Kyocera ECOSYS P2040dn", "", false},
	} {
		if Looks(c.name) != c.label || Language(c.name) != c.lang {
			t.Errorf("%s : %v %q", c.name, Looks(c.name), Language(c.name))
		}
	}
}

func TestTestLabel(t *testing.T) {
	z, _ := TestLabel("zpl", "Presse ^test~", "file Étiq")
	if !strings.HasPrefix(string(z), "^XA") || !strings.Contains(string(z), "^XZ") || strings.Contains(string(z), "test~") {
		t.Fatal(string(z))
	}
	e, _ := TestLabel("epl", `a"b`, "x")
	if !strings.Contains(string(e), "P1") || strings.Contains(string(e), `a"b`) {
		t.Fatal(string(e))
	}
	if _, err := TestLabel("pcl", "", ""); err == nil {
		t.Fatal("langage inconnu accepté")
	}
}

// fakeZebra répond à ~HS / ~HI / UQ sur 127.0.0.1.
func fakeZebra(t *testing.T, hs string) string {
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
				buf := make([]byte, 64)
				n, _ := c.Read(buf)
				switch s := string(buf[:n]); {
				case strings.Contains(s, "~HS"):
					_, _ = io.WriteString(c, hs)
				case strings.Contains(s, "~HI"):
					_, _ = io.WriteString(c, hi)
				case strings.Contains(s, "UQ"):
					_, _ = io.WriteString(c, "UKQ1935HLU V4.70.1A\r\nS4 D10\r\n")
				}
			}()
		}
	}()
	return ln.Addr().String()
}

func TestQuery(t *testing.T) {
	addr := fakeZebra(t, hsAlarm)
	st, err := Query(context.Background(), addr, "zpl", time.Second)
	if err != nil || !st.PaperOut || st.Model != "ZD421-300dpi" {
		t.Fatalf("%+v %v", st, err)
	}
	st, err = Query(context.Background(), addr, "epl", 300*time.Millisecond)
	if err != nil || st.Model != "UKQ1935HLU" {
		t.Fatalf("%+v %v", st, err)
	}
	if _, err := Query(context.Background(), addr, "dymo", time.Second); err == nil {
		t.Fatal("langage inconnu accepté")
	}
}
