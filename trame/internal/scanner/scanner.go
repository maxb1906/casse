package scanner

import (
	"sort"
	"strings"
	"unicode"
)

// DefaultReference est la chaîne du code-barres de test : elle contient des
// caractères qui diffèrent entre QWERTY, AZERTY et QWERTZ.
const DefaultReference = "AQWZM-1290.ay/"

// Simulate renvoie ce que le poste reçoit quand un lecteur configuré en
// scanner lit ref, le poste étant en pc. capsLock inverse la casse des lettres.
func Simulate(ref string, scanner, pc *Layout, capsLock bool) string {
	var sb strings.Builder
	for _, r := range ref {
		k, ok := scanner.KeyFor(r)
		if !ok {
			sb.WriteRune('?')
			continue
		}
		c := pc.Type(k)
		if c == 0 {
			continue // touche morte ou absente : rien ne s'affiche
		}
		if capsLock && unicode.IsLetter(c) {
			if unicode.IsUpper(c) {
				c = unicode.ToLower(c)
			} else {
				c = unicode.ToUpper(c)
			}
		}
		sb.WriteRune(c)
	}
	return sb.String()
}

// Candidate est une hypothèse de configuration.
type Candidate struct {
	Scanner  string  `json:"scanner"`
	PC       string  `json:"pc"`
	CapsLock bool    `json:"caps_lock"`
	Score    float64 `json:"score"`
	Expected string  `json:"expected"`
}

// Diagnosis est le résultat d'un test de lecture.
type Diagnosis struct {
	Reference string      `json:"reference"`
	Received  string      `json:"received"`
	Match     bool        `json:"match"`
	Kind      string      `json:"kind"` // ok, layout, capslock, dropped, extra, garbled, empty
	Best      *Candidate  `json:"best,omitempty"`
	Others    []Candidate `json:"others,omitempty"`
	Prefix    string      `json:"prefix,omitempty"`
	Suffix    string      `json:"suffix,omitempty"`
	Missing   int         `json:"missing"`
	Probable  bool        `json:"probable,omitempty"` // diagnostic de disposition avec lecture partiellement altérée
}

// similarity : 1 - distance de Levenshtein normalisée.
func similarity(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 && len(rb) == 0 {
		return 1
	}
	d := make([]int, len(rb)+1)
	for j := range d {
		d[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		prev := d[0]
		d[0] = i
		for j := 1; j <= len(rb); j++ {
			tmp := d[j]
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[j] = min(d[j]+1, d[j-1]+1, prev+cost)
			prev = tmp
		}
	}
	return 1 - float64(d[len(rb)])/float64(max(len(ra), len(rb)))
}

// Analyze compare la chaîne reçue à la référence. pcLayout est la
// disposition du poste si connue (ex. « be »), sinon toutes sont essayées.
func Analyze(ref, received, pcLayout string) Diagnosis {
	d := Diagnosis{Reference: ref, Received: received}
	trimmed := strings.TrimRight(received, "\r\n\t")
	if trimmed == "" {
		d.Kind = "empty"
		return d
	}
	if trimmed == ref {
		d.Match, d.Kind = true, "ok"
		return d
	}
	if i := strings.Index(trimmed, ref); i >= 0 {
		d.Prefix, d.Suffix = trimmed[:i], trimmed[i+len(ref):]
		d.Kind = "extra"
		return d
	}
	var cands []Candidate
	for sid, s := range Layouts {
		for pid, p := range Layouts {
			if pcLayout != "" && pid != pcLayout {
				continue
			}
			for _, caps := range []bool{false, true} {
				exp := Simulate(ref, s, p, caps)
				cands = append(cands, Candidate{Scanner: sid, PC: pid, CapsLock: caps, Expected: exp, Score: similarity(exp, trimmed)})
			}
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].Score != cands[j].Score {
			return cands[i].Score > cands[j].Score
		}
		// à score égal : préférer sans verr. maj., puis configurations courantes
		if cands[i].CapsLock != cands[j].CapsLock {
			return !cands[i].CapsLock
		}
		return cands[i].Scanner == "us"
	})
	best := cands[0]
	d.Best = &best
	for _, c := range cands[1:] {
		if c.Score == best.Score && len(d.Others) < 3 {
			d.Others = append(d.Others, c)
		}
	}
	identity := similarity(ref, trimmed)
	switch {
	case best.Score >= 0.99 && best.Scanner != best.PC:
		d.Kind = "layout"
	case best.Score >= 0.75 && best.Scanner != best.PC && best.Score >= identity+0.2:
		d.Kind, d.Probable = "layout", true
	case best.Score >= 0.99 && best.CapsLock:
		d.Kind = "capslock"
	case len([]rune(trimmed)) < len([]rune(ref)) && identity > 0.6:
		d.Kind = "dropped"
		d.Missing = len([]rune(ref)) - len([]rune(trimmed))
	default:
		d.Kind = "garbled"
	}
	return d
}
