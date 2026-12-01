package trame

import (
	"testing"

	"github.com/maxb1906/casse/pkg/i18n"
)

func TestLocales(t *testing.T) {
	if m := i18n.Default.Missing(); len(m) > 0 {
		t.Fatal(m)
	}
	if m := i18n.Default.FormatMismatch(); len(m) > 0 {
		t.Fatal(m)
	}
}
