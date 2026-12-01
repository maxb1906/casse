package console

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/casse/pkg/app"
	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
)

func env(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", "")
}

func fakePE(version string) []byte {
	entry := func(v string) []byte {
		b := utf16le("ProductVersion")
		b = append(b, 0, 0, 0, 0) // terminateur + alignement
		b = append(b, utf16le(v)...)
		return append(b, 0, 0)
	}
	b := []byte("MZ....")
	b = append(b, entry("1.0.0.0")...) // table numérique (go-winres)
	b = append(b, entry(version)...)
	return append(b, 'x')
}

func TestSiblings(t *testing.T) {
	dir := t.TempDir()
	_ = os.Mkdir(filepath.Join(dir, ToolsDir), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ToolsDir, "presse.exe"), fakePE("1.0.0"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "feuillet.exe"), fakePE("1.0.0-rc1"), 0o755) // disposition à plat : toujours trouvée
	s := FindSiblings(dir)
	if s[0].Path != filepath.Join(dir, ToolsDir, "presse.exe") || s[3].Path != filepath.Join(dir, "feuillet.exe") || s[1].Path != filepath.Join(dir, ToolsDir, "trame.exe") {
		t.Fatalf("chemins : %+v", s)
	}
	if len(s) != 4 || !s[0].Found || s[0].Version != "1.0.0" || len(s[0].SHA256) != 64 || s[1].Found || s[3].Version != "1.0.0-rc1" || s[3].Section != "office" {
		t.Fatalf("%+v", s)
	}
	if _, err := Launch(dir, "trame"); !errors.Is(err, ErrNotFound) {
		t.Fatal("outil absent lancé")
	}
	// Vrai exe produit par make windows, s'il existe.
	if b, err := os.ReadFile("../dist/windows-amd64/outils/presse.exe"); err == nil {
		if v := PEVersion(b); v == "" {
			t.Error("version absente de presse.exe")
		} else {
			t.Log("presse.exe", v)
		}
	}
}

func fakeProviders(t *testing.T) {
	old := Providers
	t.Cleanup(func() { Providers = old })
	mk := func(id string, sev report.Severity) func(c *app.Context) *report.Report {
		return func(c *app.Context) *report.Report {
			r := c.NewReport("console.report.tools")
			r.Tool = id
			r.Add(report.Finding{Code: id + ".x", Severity: sev, Title: id + " constat"})
			return r
		}
	}
	Providers = []Provider{
		{"presse", mk("presse", report.SevProblem)},
		{"trame", func(*app.Context) *report.Report { panic("pilote") }},
		{"mire", mk("mire", report.SevOK)},
	}
}

func TestBilanCLI(t *testing.T) {
	env(t)
	fakeProviders(t)
	dir := t.TempDir()
	var out, errb bytes.Buffer
	jp := filepath.Join(t.TempDir(), "d.json")
	code := app.RunCLI(Tool(), []string{"bilan", "--out", dir, "--json", jp, "--lang", "fr"}, nil, &out, &errb)
	if code != report.ExitProblems {
		t.Fatalf("code %d %s", code, errb.String())
	}
	f, _ := os.Open(jp)
	r, err := report.Parse(f)
	f.Close()
	if err != nil || len(r.Children) != 3 || r.Worst() != report.SevCritical {
		t.Fatalf("%v %+v", err, r)
	}
	if r.Children[1].Findings[0].Code != "casse.bilan.failed" || !strings.Contains(r.Children[1].Findings[0].Detail, "pilote") {
		t.Fatalf("panne non isolée : %+v", r.Children[1])
	}
	tk := r.Ticket(10)
	if n := strings.Count(tk, "\n") + 1; n < 5 || n > 10 || !strings.Contains(tk, "presse constat") {
		t.Fatalf("ticket (%d lignes) :\n%s", n, tk)
	}
	if strings.Count(out.String(), tk[:20]) != 1 {
		t.Fatalf("ticket affiché %d fois", strings.Count(out.String(), tk[:20]))
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 2 {
		t.Fatalf("dossier : %v", files)
	}
	// Second enregistrement : nouveaux noms, rien n'est écrasé.
	h, _ := os.ReadFile(filepath.Join(dir, files[0].Name()))
	paths, err := SaveDossier(r, dir)
	if err != nil || len(paths) != 2 || !strings.Contains(paths[0], "(2)") {
		t.Fatal(paths, err)
	}
	h2, _ := os.ReadFile(filepath.Join(dir, files[0].Name()))
	if !bytes.Equal(h, h2) {
		t.Fatal("dossier précédent modifié")
	}
	html, _ := os.ReadFile(paths[0])
	for _, s := range []string{"presse constat", "mire constat", "Dossier d&#39;intervention"} {
		if !bytes.Contains(html, []byte(s)) {
			t.Errorf("HTML sans %q", s)
		}
	}
}

func TestToolsCommand(t *testing.T) {
	env(t)
	dir := t.TempDir()
	old := exeDir
	exeDir = func() string { return dir }
	t.Cleanup(func() { exeDir = old })
	var out bytes.Buffer
	if code := app.RunCLI(Tool(), []string{"tools", "--lang", "nl"}, nil, &out, &out); code != report.ExitWarnings {
		t.Fatalf("%d %s", code, out.String())
	}
	_ = os.Mkdir(filepath.Join(dir, ToolsDir), 0o755)
	for _, n := range []string{"presse.exe", "trame.exe", "mire.exe", "feuillet.exe"} {
		_ = os.WriteFile(filepath.Join(dir, ToolsDir, n), fakePE("1.0.0"), 0o755)
	}
	out.Reset()
	if code := app.RunCLI(Tool(), []string{"tools"}, nil, &out, &out); code != report.ExitOK {
		t.Fatalf("%d %s", code, out.String())
	}
}

func TestLocales(t *testing.T) {
	if m := i18n.Default.Missing(); len(m) > 0 {
		t.Fatal(m)
	}
	if m := i18n.Default.FormatMismatch(); len(m) > 0 {
		t.Fatal(m)
	}
	l := i18n.For("en")
	for _, s := range Catalog {
		if k := "console.ui.tool." + s.ID; l.T(k) == k {
			t.Error(k)
		}
	}
}
