package mib

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Enterprises : numéros IANA des constructeurs d'imprimantes courants.
var Enterprises = map[int]string{
	11: "HP", 367: "Ricoh", 1347: "Kyocera", 2435: "Brother", 1602: "Canon", 253: "Xerox", 641: "Lexmark",
	18334: "Konica Minolta", 2385: "Sharp", 1248: "Epson", 2001: "OKI", 1129: "Toshiba", 236: "Samsung",
	674: "Dell", 26696: "Zebra", 10642: "Zebra", 683: "Develop", 1552: "Olivetti", 40463: "Pantum",
}

// VendorName renvoie le constructeur (sysObjectID, puis sysDescr).
func VendorName(ent int, descr string) string {
	if v, ok := Enterprises[ent]; ok {
		return v
	}
	d := strings.ToLower(descr)
	for _, v := range []string{"HP", "Ricoh", "Kyocera", "Brother", "Canon", "Xerox", "Lexmark", "Konica", "Sharp", "Epson", "OKI", "Zebra"} {
		if strings.Contains(d, strings.ToLower(v)) {
			if v == "Konica" {
				return "Konica Minolta"
			}
			return v
		}
	}
	return ""
}

var nonGenuineRe = regexp.MustCompile(`(?i)(non[- ]?(genuine|original|hp|oem)|nicht original|not genuine|unknown (toner|cartridge|supply|ink)|compatible|refill|generic|3rd party|third[- ]party)`)

// looksNonGenuine repère les libellés de consommables que les constructeurs
// utilisent pour signaler un consommable non d'origine.
func looksNonGenuine(desc string) bool { return nonGenuineRe.MatchString(desc) }

// serviceCodeRe reconnaît les codes service usuels dans les messages
// d'alerte (Ricoh « SC542 », Kyocera « C6000 », HP « 49.4C02 » / « 50.1 »,
// Brother « Error 46 »…). Indicatif : affiché comme preuve, pas comme diagnostic.
var serviceCodeRe = regexp.MustCompile(`\b(SC ?\d{3,4}(-\d{1,2})?|C\d{4}|\d{2}\.[0-9A-F]{1,2}(\.[0-9A-F]{2})?|[0-9]{2}\.[0-9A-F]{4}|E-?\d{3,4}|Error \d{2,3}|F\d{3})\b`)

// ServiceCode extrait un éventuel code service d'un message.
func ServiceCode(s string) string { return serviceCodeRe.FindString(s) }

// vendorCounters décrit les compteurs privés connus. Ces OID proviennent de
// la documentation publique des constructeurs et de relevés publiés ; ils
// sont marqués Vendor=true et doivent être validés sur matériel réel
// (TESTS_WINDOWS.md, section Presse).
type counterTable struct {
	names, values string // tables à parcourir (noms facultatifs)
	label         string // préfixe si pas de nom
}

type fixedCounter struct{ oid, name string }

var vendorTables = map[int][]counterTable{
	367:  {{names: "1.3.6.1.4.1.367.3.2.1.2.19.5.1.5", values: "1.3.6.1.4.1.367.3.2.1.2.19.5.1.9"}}, // ricohEngCounterTable
	1602: {{values: "1.3.6.1.4.1.1602.1.11.1.3.1.4", label: "Canon"}},                                  // compteurs Canon par code
	253:  {{values: "1.3.6.1.4.1.253.8.53.13.2.1.6.1.20", label: "Xerox"}},                             // xcmHrDevDetailValueInteger
}

var vendorFixed = map[int][]fixedCounter{
	1347: { // Kyocera
		{"1.3.6.1.4.1.1347.42.3.1.1.1.1.1", "total"},
		{"1.3.6.1.4.1.1347.42.3.1.2.1.1.1.1", "printer.mono"},
		{"1.3.6.1.4.1.1347.42.3.1.2.1.1.1.3", "printer.color"},
		{"1.3.6.1.4.1.1347.42.3.1.2.1.1.2.1", "copy.mono"},
		{"1.3.6.1.4.1.1347.42.3.1.2.1.1.2.3", "copy.color"},
		{"1.3.6.1.4.1.1347.42.3.1.3.1.1.1", "scan.copy"},
	},
}

func collectVendor(s Source, p *Printer) {
	if p.LifeCount >= 0 {
		p.Counters = append(p.Counters, Counter{Name: "prtMarkerLifeCount", Value: p.LifeCount, OID: oidPrtLifeCount + ".1.1"})
	}
	for _, t := range vendorTables[p.Enterprise] {
		vals, err := s.Walk(t.values)
		if err != nil || len(vals) == 0 {
			continue
		}
		names := map[string]string{}
		if t.names != "" {
			if nv, err := s.Walk(t.names); err == nil {
				for _, v := range nv {
					names[strings.TrimPrefix(v.OID, t.names+".")] = strings.TrimSpace(v.Str)
				}
			}
		}
		for _, v := range vals {
			if v.Missing {
				continue
			}
			idx := strings.TrimPrefix(v.OID, t.values+".")
			n := names[idx]
			if n == "" {
				n = t.label + " #" + idx
			}
			p.Counters = append(p.Counters, Counter{Name: n, Value: v.Int, OID: v.OID, Vendor: true})
		}
	}
	if fx := vendorFixed[p.Enterprise]; len(fx) > 0 {
		oids := make([]string, len(fx))
		for i, f := range fx {
			oids[i] = f.oid
		}
		if m, err := s.Get(oids...); err == nil {
			for _, f := range fx {
				if v, ok := m[f.oid]; ok && !v.Missing && v.Type != "" {
					p.Counters = append(p.Counters, Counter{Name: f.name, Value: v.Int, OID: f.oid, Vendor: true})
				}
			}
		}
	}
}

// ColorTotals estime les totaux couleur/mono à partir des compteurs
// privés nommés (« color », « couleur », « black & white », « mono »).
// ok=false si aucun compteur exploitable : ne jamais inventer de répartition.
func ColorTotals(cs []Counter) (mono, color int64, ok bool) {
	for _, c := range cs {
		n := strings.ToLower(c.Name)
		if !c.Vendor || strings.Contains(n, "total") {
			continue
		}
		switch {
		case strings.Contains(n, "color") || strings.Contains(n, "colour") || strings.Contains(n, "couleur"):
			color += c.Value
			ok = true
		case strings.Contains(n, "mono") || strings.Contains(n, "black & white") || strings.Contains(n, "b&w") || strings.Contains(n, "black and white"):
			mono += c.Value
			ok = true
		}
	}
	return
}

// SortCounters trie par nom.
func SortCounters(cs []Counter) {
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].Vendor != cs[j].Vendor {
			return !cs[i].Vendor
		}
		a, b := cs[i].Name, cs[j].Name
		if x, err1 := strconv.Atoi(a); err1 == nil {
			if y, err2 := strconv.Atoi(b); err2 == nil {
				return x < y
			}
		}
		return a < b
	})
}
