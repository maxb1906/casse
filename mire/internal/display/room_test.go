package display

import (
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/casse/mire/internal/edid"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/winutil"
)

func proj(name string, w, h int) *edid.EDID {
	return &edid.EDID{Name: name, Timings: []edid.Timing{{HActive: w, VActive: h, Preferred: true}},
		CTA: &edid.CTA{BasicAudio: true}}
}

func codesOf(t *testing.T, lang string, s *State, r Room) string {
	t.Helper()
	var c []string
	for _, f := range RoomFindings(i18n.For(lang), s, r) {
		c = append(c, f.Code)
		if strings.Contains(f.Title, "%!") || strings.HasPrefix(f.Title, "mire.") {
			t.Errorf("%s : %q", lang, f.Title)
		}
	}
	return strings.Join(c, " ")
}

func TestRoom(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	s := &State{CollectedAt: now,
		Adapters: []Adapter{{Name: "DisplayLink USB Device", DisplayLink: true, DriverVer: "10.2.6709.0", DriverDate: "3-11-2022"}},
		Monitors: []Monitor{
			{GDIName: `\\.\DISPLAY1`, Connector: "internal", Width: 1280, Height: 800, EDID: &edid.EDID{Name: "LG Display", WidthCM: 30, HeightCM: 19,
				Timings: []edid.Timing{{HActive: 1920, VActive: 1200, Preferred: true}}}},
			{GDIName: `\\.\DISPLAY2`, Connector: "hdmi", Width: 1280, Height: 800, EDID: proj("EPSON PJ", 1920, 1080)},
		}}
	r := Room{AudioOut: []string{"Speakers (Realtek(R) Audio)"}, Miracast: &Miracast{Supported: false, Graphics: true, WiFi: false}}
	for _, lang := range []string{"fr", "nl", "en"} {
		got := codesOf(t, lang, s, r)
		want := "mire.displaylink.driver mire.displaylink.old mire.projector mire.projector.clone mire.hdmi.noaudio mire.cec.unsupported mire.miracast.no"
		if got != want {
			t.Fatalf("%s\n%s", got, want)
		}
	}
	// Son HDMI présent, Pulse-Eight branché, pas de DisplayLink.
	s.Adapters = nil
	r = Room{AudioOut: []string{"EPSON PJ (Intel(R) Display Audio)"}, USB: []USBDevice{{VID: "2548", PID: "1002"}, {VID: "17E9", PID: "4301"}}, USB4: true}
	if got := codesOf(t, "fr", s, r); got != "mire.displaylink.nodriver mire.dock.usb4 mire.projector mire.projector.clone mire.cec.pulseeight" {
		t.Fatal(got)
	}
	// Bureau sans salle : rien.
	if got := codesOf(t, "fr", &State{Monitors: s.Monitors[:1]}, Room{}); got != "" {
		t.Fatal(got)
	}
}

func TestProjectorHeuristics(t *testing.T) {
	m := Monitor{Connector: "hdmi", EDID: &edid.EDID{Name: "XYZ", Timings: []edid.Timing{{HActive: 1280, VActive: 800, Preferred: true}}}}
	if !m.IsProjector() {
		t.Fatal("WXGA sans taille : projecteur")
	}
	m.EDID.WidthCM, m.EDID.HeightCM = 52, 32
	if m.IsProjector() {
		t.Fatal("écran de bureau pris pour un projecteur")
	}
	tv := Monitor{Connector: "hdmi", EDID: &edid.EDID{Name: "SAMSUNG", WidthCM: 160, HeightCM: 90}}
	if !tv.IsTV() {
		t.Fatal("TV 72 pouces")
	}
}

func TestParsers(t *testing.T) {
	if v, p, ok := ParseUSBID(`USB\VID_2548&PID_1002\5&2a1&0&3`); !ok || v != "2548" || p != "1002" {
		t.Fatal(v, p)
	}
	if _, _, ok := ParseUSBID(`HID\VID_046D`); ok {
		t.Fatal("HID accepté")
	}
	for _, c := range []struct {
		out         string
		sup, gr, wf bool
	}{
		{"    Wireless Display Supported: Yes (Graphics Driver: Yes, Wi-Fi Driver: Yes)\r\n", true, true, true},
		{"    Affichage sans fil pris en charge : Non (Pilote graphique : Oui, Pilote Wi-Fi : Non)", false, true, false},
		{"    Draadloze weergave ondersteund: Ja (Grafisch stuurprogramma: Ja, Wi-Fi-stuurprogramma: Ja)", true, true, true},
	} {
		m := ParseMiracast(c.out)
		if m == nil || m.Supported != c.sup || m.Graphics != c.gr || m.WiFi != c.wf {
			t.Errorf("%q → %+v", c.out, m)
		}
	}
	if ParseMiracast("There is no wireless interface on the system.") != nil {
		t.Fatal("sans Wi-Fi")
	}
}

func TestAudioOutputs(t *testing.T) {
	reg := winutil.NewMemRegistry()
	set := func(k string, v winutil.Value) {
		if err := reg.Set(winutil.HKLM, k, v); err != nil {
			t.Fatal(err)
		}
	}
	set(renderKey+`\{a}`, winutil.DWORD("DeviceState", 1))
	set(renderKey+`\{a}\Properties`, winutil.SZ(audioProps[0], "EPSON PJ"))
	set(renderKey+`\{a}\Properties`, winutil.SZ(audioProps[1], "Intel(R) Display Audio"))
	set(renderKey+`\{b}`, winutil.DWORD("DeviceState", 4)) // débranché
	set(renderKey+`\{b}\Properties`, winutil.SZ(audioProps[0], "Casque"))
	got := AudioOutputs(reg)
	if len(got) != 1 || got[0] != "EPSON PJ — Intel(R) Display Audio" {
		t.Fatal(got)
	}
}
