package presse

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/casse/pkg/app"
	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
	"github.com/maxb1906/casse/pkg/testbench"
	"github.com/maxb1906/casse/presse/internal/ipp"
)

func bench(t *testing.T) (snmp, ippPort, raw int, rawL *testbench.RawListener, srv *ipp.TestServer) {
	t.Helper()
	recs, _ := testbench.LoadSNMPRec("../pkg/testbench/testdata/hp-m404.snmprec")
	a, err := testbench.StartSNMPAgent("127.0.0.1:0", recs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	srv = ipp.NewTestServer("HP LaserJet Pro M404dn")
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: time.Second}
	go func() { _ = hs.Serve(ln) }()
	t.Cleanup(func() { _ = hs.Close() })
	rawL, _ = testbench.StartRaw("127.0.0.1:0", map[string]string{"@PJL INFO PAGECOUNT": "48213"})
	t.Cleanup(func() { _ = rawL.Close() })
	return a.Port(), ln.Addr().(*net.TCPAddr).Port, rawL.Port(), rawL, srv
}

func env(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", "")
}

func TestCLIProbe(t *testing.T) {
	env(t)
	s, ip, raw, _, _ := bench(t)
	dir := t.TempDir()
	jp := filepath.Join(dir, "r.json")
	var out, errb bytes.Buffer
	code := app.RunCLI(Tool(), []string{"probe", "127.0.0.1", "--snmp-port", strconv.Itoa(s), "--ipp-port", strconv.Itoa(ip),
		"--raw-port", strconv.Itoa(raw), "--timeout", "1000", "--json", jp, "--html", filepath.Join(dir, "r.html"), "--lang", "nl"}, nil, &out, &errb)
	if code != report.ExitProblems {
		t.Fatalf("code %d\n%s\n%s", code, out.String(), errb.String())
	}
	f, _ := os.Open(jp)
	r, err := report.Parse(f)
	f.Close()
	if err != nil || r.Language != "nl" || len(r.Sections) == 0 {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "[casse/presse") || strings.Count(out.String(), "\n") > 11 {
		t.Fatalf("ticket:\n%s", out.String())
	}
	h, _ := os.ReadFile(filepath.Join(dir, "r.html"))
	if !strings.Contains(string(h), "PHBQK12345") {
		t.Fatal("HTML sans numéro de série")
	}
}

func TestCLITestpage(t *testing.T) {
	env(t)
	_, ip, raw, rawL, srv := bench(t)
	var out, errb bytes.Buffer
	// Refus sans « oui » : rien n'est imprimé.
	code := app.RunCLI(Tool(), []string{"testpage", "127.0.0.1", "--port", strconv.Itoa(raw), "--language", "ps", "--lang", "fr"}, strings.NewReader("non\n"), &out, &errb)
	if code != report.ExitRefused || len(rawL.Jobs()) != 0 {
		t.Fatalf("refus: %d %d", code, len(rawL.Jobs()))
	}
	code = app.RunCLI(Tool(), []string{"testpage", "127.0.0.1", "--port", strconv.Itoa(raw), "--language", "ps", "--yes"}, nil, &out, &errb)
	time.Sleep(150 * time.Millisecond)
	if code != report.ExitOK || len(rawL.Jobs()) != 1 || !bytes.Contains(rawL.Jobs()[0], []byte("%!PS-Adobe-3.0")) {
		t.Fatalf("impression 9100: %d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "IP source") {
		t.Fatal("aperçu absent du récapitulatif")
	}
	// IPP
	code = app.RunCLI(Tool(), []string{"testpage", "ipp://127.0.0.1:" + strconv.Itoa(ip) + "/ipp/print", "--via", "ipp", "--language", "text", "--yes"}, nil, &out, &errb)
	if code != report.ExitOK || len(srv.Received()) != 1 {
		t.Fatalf("impression IPP: %d %s", code, errb.String())
	}
}

func TestCLIScanAndFleet(t *testing.T) {
	env(t)
	s, _, raw, _, _ := bench(t)
	dir := t.TempDir()
	var out, errb bytes.Buffer
	csvp := filepath.Join(dir, "parc.csv")
	code := app.RunCLI(Tool(), []string{"fleet", "127.0.0.1", "-o", csvp, "--snmp-port", strconv.Itoa(s), "--raw-port", strconv.Itoa(raw), "--timeout", "800"}, nil, &out, &errb)
	if code != report.ExitOK {
		t.Fatalf("%d %s", code, errb.String())
	}
	b, _ := os.ReadFile(csvp)
	if !bytes.Contains(b, []byte("PHBQK12345")) || !bytes.Contains(b, []byte("48213")) {
		t.Fatalf("CSV: %s", b)
	}
	if c := app.RunCLI(Tool(), []string{"scan"}, nil, &out, &errb); c != report.ExitUsage {
		t.Fatal("plage obligatoire", c)
	}
}

func TestGUIMethods(t *testing.T) {
	env(t)
	s, ip, raw, _, _ := bench(t)
	b := app.NewBridge(Tool(), nil, nil)
	t.Cleanup(func() { _ = b.Close() })
	args, _ := json.Marshal(map[string]any{"target": "127.0.0.1", "SNMPPort": s, "IPPPort": ip, "RawPort": raw, "timeout_ms": 800})
	res, err := b.CallJSON(t.Context(), "probe", string(args))
	if err != nil || !strings.Contains(res, "presse.supply.low") {
		t.Fatal(err, len(res))
	}
	if _, err := b.CallJSON(t.Context(), "probe", `{"target":""}`); err == nil {
		t.Fatal("cible vide acceptée")
	}
}

func TestLocaleCompleteness(t *testing.T) {
	if m := i18n.Default.Missing(); len(m) > 0 {
		t.Fatalf("traductions manquantes: %v", m)
	}
	if m := i18n.Default.FormatMismatch(); len(m) > 0 {
		t.Fatalf("verbes fmt incohérents: %v", m)
	}
}
