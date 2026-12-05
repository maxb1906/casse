package alltools

import (
	"io/fs"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/maxb1906/casse/mire"
	"github.com/maxb1906/casse/presse"
	"github.com/maxb1906/casse/trame"
	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/uikit"
)

var (
	reT    = regexp.MustCompile(`\bt\("([a-z0-9_.-]+)"`)
	reData = regexp.MustCompile(`data-i18n="([a-z0-9_.-]+)"`)
)

// Toute clé littérale utilisée par une interface (t("…"), data-i18n)
// existe en FR, NL et EN.
func TestFrontendKeys(t *testing.T) {
	tools := []func() *app.Tool{presse.Tool, trame.Tool, mire.Tool}
	msgs := map[string]map[string]string{}
	for _, l := range []string{"fr", "nl", "en", "de"} {
		msgs[l] = i18n.Default.Messages(l)
	}
	missing := map[string]bool{}
	total := 0
	for _, mk := range tools {
		tool := mk()
		fsys := uikit.Merge(tool.Assets)
		werr := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || (!strings.HasSuffix(p, ".js") && !strings.HasSuffix(p, ".html")) {
				return nil
			}
			b, _ := fs.ReadFile(fsys, p)
			for _, re := range []*regexp.Regexp{reT, reData} {
				for _, m := range re.FindAllStringSubmatch(string(b), -1) {
					k := m[1]
					if strings.HasSuffix(k, ".") { // préfixe de clé dynamique
						continue
					}
					total++
					for l, mm := range msgs {
						if _, ok := mm[k]; !ok {
							missing[tool.ID+" "+p+" : "+k+" ("+l+")"] = true
						}
					}
				}
			}
			return nil
		})
		if werr != nil {
			t.Fatal(werr)
		}
	}
	if total < 150 { // ~175 depuis le départ de Feuillet (dépôt autonome)
		t.Fatalf("seulement %d clés trouvées : extraction cassée ?", total)
	}
	if len(missing) > 0 {
		var l []string
		for k := range missing {
			l = append(l, k)
		}
		sort.Strings(l)
		t.Fatalf("%d clés manquantes :\n%s", len(l), strings.Join(l, "\n"))
	}
	t.Logf("%d usages de clés vérifiés dans les 5 interfaces", total)
}

// Catalogues complets et formats cohérents, toutes suites chargées ensemble.
func TestCatalogs(t *testing.T) {
	if m := i18n.Default.Missing(); len(m) > 0 {
		t.Fatal(m)
	}
	if m := i18n.Default.FormatMismatch(); len(m) > 0 {
		t.Fatal(m)
	}
	// Commandes CLI : résumé traduit pour chaque outil.
	for _, mk := range []func() *app.Tool{presse.Tool, trame.Tool, mire.Tool} {
		tool := mk()
		for _, c := range tool.Commands {
			for _, lang := range []string{"fr", "nl", "en"} {
				if _, ok := i18n.Default.Messages(lang)[c.Summary]; !ok {
					t.Errorf("%s %s : %s absent (%s)", tool.ID, c.Name, c.Summary, lang)
				}
			}
		}
		if _, ok := i18n.Default.Messages("nl")[tool.TitleKey]; !ok {
			t.Errorf("titre %s", tool.TitleKey)
		}
	}
}

// L'allemand est complet pour les trois outils : le socle l'active.
func TestGerman(t *testing.T) {
	_ = presse.Tool
	if !slices.Contains(i18n.Default.Languages(), "de") {
		t.Fatalf("langues = %v, allemand attendu", i18n.Default.Languages())
	}
	if got := i18n.Default.T("de", "presse.err.jammed"); got != "Papierstau" {
		t.Errorf("presse.err.jammed (de) = %q", got)
	}
}
