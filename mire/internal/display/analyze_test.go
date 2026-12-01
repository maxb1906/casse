package display

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/casse/mire/internal/edid"
	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
)

func corpusEDID(t *testing.T, name string) *edid.EDID {
	b, err := os.ReadFile("../edid/testdata/corpus/" + name)
	if err != nil {
		t.Fatal(err)
	}
	h, _, _ := strings.Cut(string(b), "----------------")
	var raw []byte
	for _, l := range strings.Split(h, "\n") {
		if x, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(l), " ", "")); err == nil {
			raw = append(raw, x...)
		}
	}
	raw = raw[:(1+int(raw[126]))*128]
	e, err := edid.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAnalyze(t *testing.T) {
	lg := corpusEDID(t, "Digital_Goldstar_GSM5B9A_8CB5D1473060.txt") // 4K 144 Hz HDR
	dell := corpusEDID(t, "Digital_Dell_DEL4148_5ED10A594046.txt")
	s := &State{
		Adapters: []Adapter{{Name: "Microsoft Basic Display Adapter", Service: "BasicDisplay", Basic: true}},
		Monitors: []Monitor{
			{GDIName: `\\.\DISPLAY1`, Connector: "hdmi", Width: 3840, Height: 2160, Refresh: 60, Scale: 150, EDID: lg, HDRSupported: true, ColorEncoding: "ycbcr420"},
			{GDIName: `\\.\DISPLAY2`, Connector: "dp", Width: 1600, Height: 900, Refresh: 60, Scale: 100, EDID: dell},
		},
		Apps: []AppDPI{{Name: "ancienlogiciel.exe", Awareness: "unaware"}, {Name: "explorer.exe", Awareness: "per-monitor-v2"}},
		TDRs: []TDR{{Time: time.Now(), Source: "display-4101"}},
	}
	fs := Analyze(i18n.For("fr"), s)
	got := map[string]report.Finding{}
	for _, f := range fs {
		got[f.Code] = f
		if strings.HasPrefix(f.Title, "mire.") || strings.Contains(f.Title, "%!") {
			t.Errorf("non traduit: %s %q", f.Code, f.Title)
		}
	}
	for _, w := range []string{"mire.adapter.basic", "mire.refresh.low", "mire.color.ycbcr", "mire.hdr.off", "mire.res.nonnative", "mire.dpi.mixed", "mire.tdr"} {
		if _, ok := got[w]; !ok {
			t.Errorf("manque %s", w)
		}
	}
	if f := got["mire.refresh.low"]; !strings.Contains(f.Title, "144") || !strings.Contains(f.Detail, "HDMI 1.4") {
		t.Errorf("cause fréquence: %q / %q", f.Title, f.Detail)
	}
	if !strings.Contains(got["mire.dpi.mixed"].Detail, "ancienlogiciel.exe") {
		t.Error("applications non DPI-aware absentes")
	}
	if !strings.Contains(got["mire.res.nonnative"].Title, "1920x1080") {
		t.Error(got["mire.res.nonnative"].Title)
	}
}

func TestHealthy(t *testing.T) {
	dell := corpusEDID(t, "Digital_Dell_DEL4148_5ED10A594046.txt")
	s := &State{Monitors: []Monitor{{GDIName: `\\.\DISPLAY1`, Connector: "dp", Width: 1920, Height: 1080, Refresh: 60, Scale: 100, EDID: dell}}}
	fs := Analyze(i18n.For("en"), s)
	if len(fs) != 1 || fs[0].Code != "mire.ok" {
		t.Fatalf("%+v", fs)
	}
	if ConnectorName(5) != "hdmi" || ConnectorName(0x80000000) != "internal" {
		t.Fatal("connecteurs")
	}
}
