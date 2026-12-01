package usb

import (
	"strings"
	"testing"

	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
)

// Descripteurs réels (FTDI FT232R, disque USB 3 générique).
var (
	ftdiDev = []byte{0x12, 0x01, 0x00, 0x02, 0x00, 0x00, 0x00, 0x08, 0x03, 0x04, 0x01, 0x60, 0x00, 0x06, 0x01, 0x02, 0x03, 0x01}
	ftdiCfg = []byte{0x09, 0x02, 0x20, 0x00, 0x01, 0x01, 0x00, 0xA0, 0x2D,
		0x09, 0x04, 0x00, 0x00, 0x02, 0xFF, 0xFF, 0xFF, 0x02,
		0x07, 0x05, 0x81, 0x02, 0x40, 0x00, 0x00, 0x07, 0x05, 0x02, 0x02, 0x40, 0x00, 0x00}
	diskDev = []byte{0x12, 0x01, 0x20, 0x03, 0x00, 0x00, 0x00, 0x09, 0x0B, 0x05, 0x37, 0x17, 0x00, 0x01, 0x01, 0x02, 0x03, 0x01}
	diskCfg = []byte{0x09, 0x02, 0x2C, 0x00, 0x01, 0x01, 0x00, 0x80, 0x70,
		0x09, 0x04, 0x00, 0x00, 0x02, 0x08, 0x06, 0x50, 0x00}
	str = []byte{0x0E, 0x03, 'F', 0, 'T', 0, '2', 0, '3', 0, '2', 0, 'R', 0}
)

func TestDescriptors(t *testing.T) {
	d, err := ParseDeviceDescriptor(ftdiDev)
	if err != nil || d.VID != 0x0403 || d.PID != 0x6001 || d.USBVersion() != "2.0" || d.BcdDevice != 0x0600 {
		t.Fatalf("%+v %v", d, err)
	}
	c, err := ParseConfigDescriptor(ftdiCfg)
	if err != nil || c.MaxPowerMA(false) != 90 || len(c.Interfaces) != 1 || c.Interfaces[0].Class != 0xFF || !c.RemoteWakeup || c.SelfPowered {
		t.Fatalf("%+v %v", c, err)
	}
	dc, _ := ParseConfigDescriptor(diskCfg)
	if dc.MaxPowerMA(true) != 896 || dc.MaxPowerMA(false) != 224 {
		t.Fatal(dc.MaxPowerMA(true))
	}
	if ParseStringDescriptor(str) != "FT232R" {
		t.Fatal(ParseStringDescriptor(str))
	}
	if _, err := ParseDeviceDescriptor(ftdiDev[:10]); err == nil {
		t.Fatal("tronqué")
	}
	if BCD(0x0320) != "3.2" || BCD(0x0110) != "1.1" || BCD(0x0201) != "2.01" {
		t.Fatal(BCD(0x0320), BCD(0x0110), BCD(0x0201))
	}
	h, err := ParseHubDescriptor([]byte{0x09, 0x29, 0x04, 0xE9, 0x00, 0x32, 0x64, 0x00, 0xFF})
	if err != nil || h.Ports != 4 || h.PowerOn2GoodMS != 100 {
		t.Fatal(h, err)
	}
}

func mustDev(b []byte) *DeviceDescriptor { d, _ := ParseDeviceDescriptor(b); return &d }
func mustCfg(b []byte) *ConfigDescriptor { c, _ := ParseConfigDescriptor(b); return &c }

// simTree construit un arbre simulé couvrant les cas du terrain.
func simTree() *Tree {
	pl := &DeviceDescriptor{BcdUSB: 0x0110, VID: 0x067B, PID: 0x2303, BcdDevice: 0x0300}
	busHub := &Node{Kind: "hub", Name: "Hub USB 2.0 générique", Connection: 1, Speed: SpeedHigh, Hub: &HubInfo{Ports: 4, SelfPowered: false},
		Device: &DeviceDescriptor{BcdUSB: 0x0200, VID: 0x05E3, PID: 0x0608}, Depth: 2, Path: "1-2",
		Children: []*Node{
			{Kind: "device", Name: "Disque Seagate", Port: 1, Path: "1-2.1", Connection: 1, Speed: SpeedHigh, HasV2: true, PortUSB3: false,
				Device: mustDev(diskDev), Config: mustCfg(diskCfg), Depth: 3, SSCapable: true},
			{Kind: "device", Name: "Prolific USB-to-Serial Comm Port", Port: 2, Path: "1-2.2", Connection: 1, Speed: SpeedFull, Problem: 10,
				Device: pl, COMPort: "COM5", Depth: 3},
			{Kind: "port", Port: 3, Path: "1-2.3", Connection: 2, Depth: 3},
		}}
	root := &Node{Kind: "roothub", Name: "Concentrateur racine USB (USB 3.0)", Hub: &HubInfo{Ports: 4, SelfPowered: true, USB3: true, Root: true}, Depth: 1,
		Children: []*Node{
			{Kind: "device", Name: "Disque USB 3", Port: 1, Path: "1-1", Connection: 1, Speed: SpeedHigh, HasV2: true, PortUSB3: true, SSCapable: true,
				Device: mustDev(diskDev), Config: mustCfg(diskCfg), Depth: 2},
			busHub,
			{Kind: "device", Name: "Dell Universal Dock D6000", Port: 3, Path: "1-3", Connection: 1, Speed: SpeedSuper, SSCapable: true, SSOperating: true,
				Device: &DeviceDescriptor{BcdUSB: 0x0310, VID: 0x17E9, PID: 0x6006, BcdDevice: 0x3104}, Depth: 2},
			{Kind: "device", Name: "FT232R USB UART", Port: 4, Path: "1-4", Connection: 1, Speed: SpeedFull, Device: mustDev(ftdiDev), Config: mustCfg(ftdiCfg),
				COMPort: "COM3", Depth: 2},
			{Kind: "port", Port: 5, Path: "1-5", Connection: 4, Depth: 2},
		}}
	on := true
	rate := 45000
	return &Tree{Controllers: []*Node{{Kind: "controller", Name: "Intel(R) USB 3.20 eXtensible Host Controller", Children: []*Node{root}}},
		SelectiveSusp: &on, ChargeRateMW: &rate}
}

func TestAnalyzeSimulatedTree(t *testing.T) {
	fs := Analyze(i18n.For("fr"), simTree())
	got := map[string]report.Finding{}
	for _, f := range fs {
		got[f.Code] = f
		if strings.HasPrefix(f.Title, "trame.") || strings.Contains(f.Title, "%!") {
			t.Errorf("non traduit: %s %q", f.Code, f.Title)
		}
	}
	for _, w := range []string{"trame.bw.cable", "trame.bw.port", "trame.problem.10", "trame.chip.pl2303.eol", "trame.chip.ftdi",
		"trame.conn.enum", "trame.conn.overcurrent", "trame.dock.displaylink", "trame.power.over", "trame.suspend.on", "trame.ucsi.charge"} {
		if _, ok := got[w]; !ok {
			t.Errorf("manque %s", w)
		}
	}
	if p := got["trame.problem.10"]; !strings.Contains(p.Detail, "PL2303") || p.Remediation == "" {
		t.Errorf("explication code 10: %+v", p)
	}
	if p := got["trame.power.over"]; p.Evidence["budget_mA"] != "100" || p.Evidence["bMaxPower_mA"] != "224" {
		t.Errorf("budget: %+v", p.Evidence)
	}
	if got["trame.chip.pl2303.eol"].Severity != report.SevProblem || got["trame.chip.ftdi"].Severity != report.SevInfo {
		t.Error("sévérités puces")
	}
	if got["trame.conn.overcurrent"].Severity != report.SevCritical {
		t.Error("surintensité")
	}
}

func TestAllExplainedProblemsTranslated(t *testing.T) {
	for _, lang := range []string{"fr", "nl", "en"} {
		l := i18n.For(lang)
		for _, c := range ExplainedProblems {
			k := "trame.prob." + itoa(int(c))
			if l.T(k) == k || l.T(k+".fix") == k+".fix" {
				t.Errorf("%s: %s manquant", lang, k)
			}
		}
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func TestHealthyTree(t *testing.T) {
	tr := &Tree{Controllers: []*Node{{Kind: "controller", Children: []*Node{{Kind: "device", Name: "Souris", Connection: 1, Speed: SpeedLow,
		Device: &DeviceDescriptor{BcdUSB: 0x0200, VID: 0x046D, PID: 0xC077}}}}}}
	fs := Analyze(i18n.For("en"), tr)
	if len(fs) != 1 || fs[0].Code != "trame.ok" {
		t.Fatalf("%+v", fs)
	}
}
