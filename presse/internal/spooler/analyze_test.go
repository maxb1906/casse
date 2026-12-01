package spooler

import (
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/eventlog"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/report"
)

func snapshot() *Snapshot {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	f := false
	return &Snapshot{
		CollectedAt: now,
		Service:     Service{State: "running", StartType: "auto"},
		Queues: []Queue{
			{Name: "HP Accueil", Driver: "HP LaserJet Pro M404-M405 PCL 6 (V3)", Port: "IP_10.1.2.30", Status: 0x80},
			{Name: "HP Accueil (Copie 1)", Driver: "HP LaserJet Pro M404-M405 PCL 6 (V3)", Port: "IP_10.1.2.30"},
			{Name: "Kyocera Compta", Driver: "Kyocera ECOSYS M5526cdw KX", Port: "WSD-1a2b"},
			{Name: "Fantôme", Driver: "HP Universal Printing PCL 6", Port: "IP_10.1.9.9"},
			{Name: "Ancienne", Driver: "HP LaserJet 4250 PCL6", Port: "IP_10.0.0.99"},
		},
		Ports: []Port{
			{Name: "IP_10.1.2.30", Kind: "tcp", Host: "10.1.2.30", PortNumber: 9100, Protocol: "raw", Reachable: ptr(true)},
			{Name: "WSD-1a2b", Kind: "wsd"},
			{Name: "IP_10.1.9.9", Kind: "tcp", Host: "10.1.9.9", PortNumber: 9100, Reachable: &f},
			{Name: "IP_10.5.5.5", Kind: "tcp", Host: "10.5.5.5"},
		},
		Drivers: []Driver{
			{Name: "HP LaserJet Pro M404-M405 PCL 6 (V3)", Environment: "Windows x64", Provider: "HP", Date: now.AddDate(-2, 0, 0), Signed: "true"},
			{Name: "Kyocera ECOSYS M5526cdw KX", Environment: "Windows x64", Provider: "Kyocera", Date: now.AddDate(-1, 0, 0), Signed: "false"},
			{Name: "HP Universal Printing PCL 6", Environment: "Windows x64", Provider: "HP", Date: now.AddDate(-1, 0, 0)},
			{Name: "HP LaserJet 4250 PCL6", Environment: "Windows x64", Provider: "HP", Date: time.Date(2009, 1, 1, 0, 0, 0, 0, time.UTC)},
			{Name: "Canon iR-ADV C5535 UFR II", Environment: "Windows x64", Provider: "Canon"},
			{Name: "Microsoft Print To PDF", Environment: "Windows x64", Provider: "Microsoft"},
		},
		Monitors:   []Component{{Name: "Standard TCP/IP Port", Builtin: true}, {Name: "PaperCut TCP/IP Port", DLL: "pc-tcpmon.dll"}},
		Processors: []Component{{Name: "winprint", Builtin: true}, {Name: "KMPrintProc", DLL: "kmpp.dll"}},
		Jobs: []Job{
			{Printer: "HP Accueil", ID: 12, Document: "Courrier.docx", User: "jdupont", Status: 0x2, Submitted: now.Add(-3 * time.Hour)},
			{Printer: "HP Accueil", ID: 13, Document: "Récent", Submitted: now.Add(-time.Minute)},
		},
		SpoolDir: `C:\Windows\System32\spool\PRINTERS`,
		SpoolFiles: []SpoolFile{
			{Name: "00012.SPL", Size: 2048, ModTime: now.Add(-3 * time.Hour)}, {Name: "00012.SHD", Size: 512, ModTime: now.Add(-3 * time.Hour)},
			{Name: "00007.SPL", Size: 4096, ModTime: now.AddDate(0, 0, -3)}, {Name: "00007.SHD", Size: 1024, ModTime: now.AddDate(0, 0, -3)},
			{Name: "FP00099.SPL", Size: 10, ModTime: now.Add(-time.Minute)},
		},
		Policies:       map[string]uint32{PolRestrictDriverInstall: 0, PolNoWarningNoElevation: 1},
		OperationalLog: &f,
		ServiceCrashes: []eventlog.Event{{EventID: 7031, Time: now.Add(-24 * time.Hour)}},
		Events:         []eventlog.Event{{EventID: 808, Level: 2, Message: "Le spouleur n'a pas pu charger un module plug-in"}, {EventID: 808, Level: 2}},
	}
}

func ptr(b bool) *bool { return &b }

func TestAnalyze(t *testing.T) {
	fs := Analyze(i18n.For("fr"), snapshot())
	got := map[string]report.Finding{}
	for _, f := range fs {
		got[f.Code] = f
		if strings.HasPrefix(f.Title, "presse.") || strings.Contains(f.Title, "%!") {
			t.Errorf("non traduit: %s %q", f.Code, f.Title)
		}
	}
	for _, want := range []string{"presse.spool.running", "presse.spool.crashes", "presse.spool.monitor.thirdparty", "presse.spool.processor.thirdparty",
		"presse.spool.job.stuck", "presse.spool.orphans", "presse.spool.queue.offline", "presse.spool.queue.copy", "presse.spool.queue.duplicate",
		"presse.spool.port.wsd", "presse.spool.port.unreachable", "presse.spool.port.orphan", "presse.spool.driver.old",
		"presse.spool.driver.unused", "presse.spool.oplog.disabled", "presse.spool.event.808", "presse.pol.restrict.off", "presse.pol.nowarning",
		"presse.pol.remoterpc", "presse.spool.driver.unsigned"} {
		if _, ok := got[want]; !ok {
			t.Errorf("manque %s", want)
		}
	}
	if o := got["presse.spool.orphans"]; !strings.Contains(o.Title, "2 fichier") {
		t.Errorf("orphelins: %q", o.Title) // 00007.SPL/.SHD seulement (12 = travail, FP récent ignoré)
	}
	if !strings.Contains(got["presse.spool.crashes"].Detail, "pc-tcpmon.dll") {
		t.Error("DLL tierce absente du constat de plantage")
	}
	if got["presse.pol.restrict.off"].Severity != report.SevCritical {
		t.Error("sévérité PrintNightmare")
	}
}

func TestStoppedAndDisabled(t *testing.T) {
	s := &Snapshot{Service: Service{State: "stopped", StartType: "disabled"}}
	fs := Analyze(i18n.For("en"), s)
	if fs[0].Code != "presse.spool.disabled" || fs[0].Severity != report.SevCritical {
		t.Fatal(fs[0])
	}
	if PolicyFindings(i18n.For("nl"), s, "x")[0].Code != "presse.pol.restrict.on" {
		t.Fatal("stratégie par défaut")
	}
}

func TestFamily(t *testing.T) {
	if family("HP LaserJet Pro M404-M405 PCL 6 (V3)") != family("HP LaserJet Pro M404 PCL-6 (V4)") {
		t.Fatal(family("HP LaserJet Pro M404-M405 PCL 6 (V3)"), family("HP LaserJet Pro M404 PCL-6 (V4)"))
	}
	if family("Microsoft Print To PDF") != "" {
		t.Fatal("famille Microsoft")
	}
}
