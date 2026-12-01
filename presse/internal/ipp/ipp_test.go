package ipp

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	m := &Message{Code: OpGetPrinterAttributes, RequestID: 7}
	g := Group{Tag: TagPrinter}
	g.Add("a", TagInteger, int32(-3), int32(5))
	g.Add("b", TagBoolean, true)
	g.Add("c", TagResolution, Resolution{600, 600, 3})
	g.Add("d", TagRange, Range{1, 99})
	g.Add("e", TagBegCollection, []Attribute{{Name: "x-dimension", Values: []Value{{TagInteger, int32(21000)}}}, {Name: "media-key", Values: []Value{{TagKeyword, "iso_a4"}}}})
	g.Add("f", TagKeyword, "un", "deux")
	m.Groups = []Group{g}
	m.Data = []byte("%PDF")
	b, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	p := got.Group(TagPrinter)
	if got.RequestID != 7 || p.Attr("a").Ints()[0] != -3 || len(p.Attr("a").Values) != 2 || p.Attr("b").Values[0].V != true ||
		p.Attr("c").Values[0].V.(Resolution).X != 600 || p.Attr("d").Values[0].V.(Range).High != 99 ||
		strings.Join(p.Attr("f").Strings(), ",") != "un,deux" || string(got.Data) != "%PDF" {
		t.Fatalf("%+v", got)
	}
	col := p.Attr("e").Values[0].V.([]Attribute)
	if col[0].Name != "x-dimension" || col[1].Values[0].V != "iso_a4" {
		t.Fatalf("collection %+v", col)
	}
	if _, err := Decode(bytes.NewReader(b[:12])); err == nil {
		t.Fatal("message tronqué accepté")
	}
}

func TestClientServer(t *testing.T) {
	s := NewTestServer("HP LaserJet Pro M404dn")
	s.Set("marker-names", TagName, "Black Cartridge")
	s.Set("marker-levels", TagInteger, int32(-3))
	s.Set("marker-types", TagKeyword, "toner-cartridge")
	s.Set("marker-colors", TagName, "#000000")
	s.Set("printer-state", TagEnum, int32(5))
	s.Set("printer-state-reasons", TagKeyword, "media-jam-error", "toner-low-warning")
	s.Set("printer-device-id", TagText, "MFG:HP;MDL:LaserJet Pro M404dn;SN:PHBQK12345;")
	s.Jobs = []Job{{ID: 12, Name: "Courrier.docx", User: "jdupont", State: "held", Reasons: []string{"job-hold-until-specified"}}}
	ts := httptest.NewServer(s)
	defer ts.Close()
	uri := strings.Replace(ts.URL, "http://", "ipp://", 1) + "/ipp/print"
	c := NewClient(3 * time.Second)
	pi, err := c.GetPrinterAttributes(context.Background(), uri)
	if err != nil {
		t.Fatal(err)
	}
	if pi.State != "stopped" || pi.MakeModel != "HP LaserJet Pro M404dn" || pi.Markers[0].Level != -3 || pi.Serial != "PHBQK12345" || len(pi.StateReasons) != 2 {
		t.Fatalf("%+v", pi)
	}
	jobs, err := c.GetJobs(context.Background(), uri)
	if err != nil || len(jobs) != 1 || jobs[0].State != "held" || jobs[0].User != "jdupont" {
		t.Fatalf("%+v %v", jobs, err)
	}
	id, err := c.PrintJob(context.Background(), uri, "test", "presse", "text/plain", []byte("Bonjour"))
	if err != nil || id != 1 || string(s.Received()[0]) != "Bonjour" {
		t.Fatal(id, err)
	}
	if _, err := c.PrintJob(context.Background(), uri, "x", "u", "application/pdf", nil); err == nil {
		t.Fatal("format refusé accepté")
	}
}

func TestSupplyAndNormalize(t *testing.T) {
	m := MarkersFromSupply([]string{"index=1;class=supplyThatIsConsumed;type=toner;unit=percent;maxcapacity=200;level=50;colorantname=cyan;"})
	if m[0].Level != 25 || m[0].Color != "cyan" {
		t.Fatal(m)
	}
	h, i, err := Normalize("ipps://10.0.0.5/ipp/print")
	if err != nil || h != "https://10.0.0.5:631/ipp/print" || i != "ipps://10.0.0.5:631/ipp/print" {
		t.Fatal(h, i, err)
	}
	if h, _, _ := Normalize("10.0.0.5"); h != "http://10.0.0.5:631/ipp/print" {
		t.Fatal(h)
	}
}
