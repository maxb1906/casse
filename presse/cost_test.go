package presse

import (
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/i18n"
)

func TestCostTexts(t *testing.T) {
	for _, lang := range []string{"fr", "nl", "en"} {
		l := i18n.For(lang)
		for _, s := range []string{l.T("presse.limit.cost", "EUR"), l.T("presse.f.cost.unknown", 2, "a, b"), l.T("presse.f.cost.unknown.fix", "x"), l.T("presse.f.server.v3", 1, "q")} {
			if strings.Contains(s, "%!") || strings.HasPrefix(s, "presse.") {
				t.Errorf("%s : %q", lang, s)
			}
		}
	}
}
