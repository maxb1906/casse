package spooler

import (
	"strings"
	"testing"

	"github.com/maxb1906/socle/v2/i18n"
)

func TestServerAudit(t *testing.T) {
	s := &Snapshot{Target: `\\PRINT01`, Policies: map[string]uint32{},
		Queues: []Queue{
			{Name: "Accueil", Driver: "HP UPD PCL 6", Shared: true, Attributes: AttrShared | AttrPublished, Location: "Rez"},
			{Name: "Compta", Driver: "Kyocera KX", Shared: true, Attributes: AttrShared},
			{Name: "Labo", Driver: "Microsoft IPP Class Driver v4", Shared: true, Attributes: AttrShared | AttrPublished, Location: "1er"},
			{Name: "Locale", Driver: "HP UPD PCL 6"},
		},
		Drivers: []Driver{
			{Name: "HP UPD PCL 6", Environment: "Windows x64", Version: 3},
			{Name: "HP UPD PCL 6", Environment: "Windows ARM64", Version: 3},
			{Name: "Kyocera KX", Environment: "Windows x64", Version: 3},
			{Name: "Kyocera KX", Environment: "Windows NT x86", Version: 3},
			{Name: "Microsoft IPP Class Driver v4", Environment: "Windows x64", Version: 4},
		}}
	st := Stats(s)
	if st.Shared != 3 || st.Published != 2 || len(st.V3) != 2 || len(st.V4) != 1 ||
		strings.Join(st.NoARM64, ",") != "Kyocera KX" || strings.Join(st.NoX86, ",") != "HP UPD PCL 6" ||
		strings.Join(st.Unpublished, ",") != "Compta" || strings.Join(st.NoLocation, ",") != "Compta" {
		t.Fatalf("%+v", st)
	}
	for _, lang := range []string{"fr", "nl", "en"} {
		fs := ServerAudit(i18n.For(lang), s)
		var codes []string
		for _, f := range fs {
			codes = append(codes, f.Code)
			if strings.HasPrefix(f.Title, "presse.") || strings.Contains(f.Title, "%!") {
				t.Errorf("%s : %q", lang, f.Title)
			}
		}
		want := "presse.server.summary presse.server.v3 presse.server.mixed presse.server.noarm64 presse.server.nox86 presse.server.unpublished presse.server.nolocation"
		if strings.Join(codes, " ") != want {
			t.Fatal(codes)
		}
		if fs[1].Severity != "warning" {
			t.Fatal(fs[1].Severity)
		}
	}
	if fs := ServerAudit(i18n.For("fr"), &Snapshot{}); len(fs) != 1 || fs[0].Code != "presse.server.noshare" {
		t.Fatal(fs)
	}
}
