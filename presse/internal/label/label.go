// Package label interroge les imprimantes d'étiquettes sur le port 9100 :
// Zebra ZPL (~HS état, ~HI identification) et EPL (UQ configuration).
//
// Prudence : une imprimante qui ne parle pas ZPL imprime les octets reçus.
// La sonde n'est donc lancée que si l'imprimante est identifiée comme une
// imprimante d'étiquettes (Looks) ou si l'opérateur le demande explicitement.
package label

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Status est l'état décodé d'une réponse ZPL ~HS.
type Status struct {
	Language      string `json:"language"` // zpl, epl
	PaperOut      bool   `json:"paper_out"`
	Paused        bool   `json:"paused"`
	HeadUp        bool   `json:"head_open"`
	RibbonOut     bool   `json:"ribbon_out"`
	ThermalDirect bool   `json:"thermal_direct,omitempty"` // pas de ruban attendu
	HeadTooHot    bool   `json:"head_too_hot,omitempty"`
	BufferFull    bool   `json:"buffer_full,omitempty"`
	LabelsQueued  int    `json:"labels_queued,omitempty"`
	Model         string `json:"model,omitempty"`
	Firmware      string `json:"firmware,omitempty"`
	DPM           int    `json:"dots_per_mm,omitempty"`
	Raw           string `json:"raw,omitempty"`
}

var (
	labelModel = regexp.MustCompile(`(?i)\b(zebra|zdesigner|dymo|brother ql|\bql-\d|tsc|honeywell|intermec|datamax|citizen cl|godex|sato|gk4[12]0|gx4[23]0|zd[2-9]\d\d|zt[2-6]\d\d|lp ?28[24]4|tlp ?28[24]4|gc420|105sl|110xi)`)
	eplModel   = regexp.MustCompile(`(?i)(lp ?28[24]4|tlp ?28[24]4|\(epl\)|\bepl\b)`)
	zebraModel = regexp.MustCompile(`(?i)(zebra|zdesigner|gk4[12]0|gx4[23]0|zd[2-9]\d\d|zt[2-6]\d\d|gc420|105sl|110xi|lp ?28[24]4|tlp ?28[24]4)`)
)

// Looks indique si un nom de modèle, de pilote ou de file désigne une
// imprimante d'étiquettes.
func Looks(names ...string) bool {
	for _, n := range names {
		if labelModel.MatchString(n) {
			return true
		}
	}
	return false
}

// Language devine le langage d'une imprimante d'étiquettes : "zpl", "epl"
// ou "" (Dymo, Brother QL… : pas d'interrogation 9100 connue).
func Language(names ...string) string {
	for _, n := range names {
		if eplModel.MatchString(n) {
			return "epl"
		}
	}
	for _, n := range names {
		if zebraModel.MatchString(n) {
			return "zpl"
		}
	}
	return ""
}

func flag(s string) bool { return strings.TrimSpace(s) == "1" }

// frames extrait les chaînes encadrées STX … ETX.
func frames(s string) []string {
	var out []string
	for {
		i := strings.IndexByte(s, 0x02)
		if i < 0 {
			return out
		}
		j := strings.IndexByte(s[i:], 0x03)
		if j < 0 {
			return append(out, s[i+1:])
		}
		out = append(out, s[i+1:i+j])
		s = s[i+j+1:]
	}
}

// ParseHS décode la réponse à ~HS (trois chaînes STX…ETX, champs séparés par
// des virgules ; ZPL II Programming Guide).
func ParseHS(resp string) (Status, error) {
	st := Status{Language: "zpl", Raw: strings.TrimSpace(resp)}
	fr := frames(resp)
	if len(fr) < 2 {
		return st, errors.New("réponse ~HS incomplète")
	}
	a := strings.Split(fr[0], ",")
	b := strings.Split(fr[1], ",")
	if len(a) < 3 || len(b) < 4 {
		return st, errors.New("réponse ~HS illisible")
	}
	// Chaîne 1 : aaa (communication), b papier épuisé, c pause, dddd longueur,
	// eee formats en mémoire tampon, f tampon plein, … , l tête trop chaude (12e).
	st.PaperOut, st.Paused = flag(a[1]), flag(a[2])
	if len(a) > 4 {
		st.LabelsQueued, _ = strconv.Atoi(strings.TrimSpace(a[4]))
	}
	if len(a) > 5 {
		st.BufferFull = flag(a[5])
	}
	if len(a) > 11 {
		st.HeadTooHot = flag(a[11])
	}
	// Chaîne 2 : mmm (fonction), n (inutilisé), o tête ouverte, p ruban épuisé,
	// q mode thermique direct, …
	st.HeadUp, st.RibbonOut = flag(b[2]), flag(b[3])
	if len(b) > 4 {
		st.ThermalDirect = flag(b[4])
	}
	if st.ThermalDirect {
		st.RibbonOut = false // le capteur de ruban n'a pas de sens en thermique direct
	}
	return st, nil
}

// ParseHI décode la réponse à ~HI : « modèle,version,dpm,mémoire,options ».
func ParseHI(resp string, st *Status) {
	fr := frames(resp)
	if len(fr) == 0 {
		fr = []string{strings.TrimSpace(resp)}
	}
	f := strings.Split(fr[0], ",")
	if len(f) > 0 {
		st.Model = strings.TrimSpace(f[0])
	}
	if len(f) > 1 {
		st.Firmware = strings.TrimSpace(f[1])
	}
	if len(f) > 2 {
		st.DPM, _ = strconv.Atoi(strings.TrimSpace(f[2]))
	}
}

// ParseUQ décode la configuration EPL renvoyée par UQ (lignes de texte :
// modèle et firmware en tête, puis réglages). EPL ne renvoie pas d'état
// papier/ruban : seule l'identification est exploitée.
func ParseUQ(resp string) (Status, error) {
	st := Status{Language: "epl", Raw: strings.TrimSpace(resp)}
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(resp, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return st, errors.New("réponse UQ vide")
	}
	f := strings.Fields(lines[0])
	if len(f) > 0 {
		st.Model = f[0]
	}
	if len(f) > 1 {
		st.Firmware = strings.Join(f[1:], " ")
	}
	return st, nil
}

// exchange envoie une commande et lit la réponse jusqu'au délai ou à la
// condition done.
func exchange(ctx context.Context, addr, cmd string, timeout time.Duration, done func(string) bool) (string, error) {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	if _, err := io.WriteString(c, cmd); err != nil {
		return "", err
	}
	var b strings.Builder
	r := bufio.NewReader(c)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		_ = c.SetReadDeadline(deadline)
		buf := make([]byte, 1024)
		n, err := r.Read(buf)
		b.Write(buf[:n])
		if done(b.String()) || err != nil {
			break
		}
	}
	if b.Len() == 0 {
		return "", fmt.Errorf("aucune réponse de %s", addr)
	}
	return b.String(), nil
}

// Query interroge une imprimante d'étiquettes dans le langage donné.
func Query(ctx context.Context, addr, lang string, timeout time.Duration) (Status, error) {
	switch lang {
	case "zpl":
		hs, err := exchange(ctx, addr, "~HS", timeout, func(s string) bool { return strings.Count(s, "\x03") >= 3 })
		if err != nil {
			return Status{Language: "zpl"}, err
		}
		st, err := ParseHS(hs)
		if err != nil {
			return st, err
		}
		if hi, err := exchange(ctx, addr, "~HI", timeout, func(s string) bool { return strings.Contains(s, "\x03") }); err == nil {
			ParseHI(hi, &st)
		}
		return st, nil
	case "epl":
		uq, err := exchange(ctx, addr, "\r\nUQ\r\n", timeout, func(string) bool { return false })
		if err != nil {
			return Status{Language: "epl"}, err
		}
		return ParseUQ(uq)
	}
	return Status{}, fmt.Errorf("langage d'étiquette inconnu : %q", lang)
}

// TestLabel renvoie une étiquette de test (≈ 50 × 25 mm) en ZPL ou EPL.
func TestLabel(lang, title, line string) ([]byte, error) {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r < 0x20 || r > 0x7e || r == '^' || r == '~' || r == '"' {
				return ' '
			}
			return r
		}, s)
	}
	t, l := clean(title), clean(line)
	switch lang {
	case "zpl":
		return []byte("^XA^CI28^PW400^LL200^FO20,20^A0N,36,36^FD" + t + "^FS^FO20,70^A0N,24,24^FD" + l +
			"^FS^FO20,110^GB360,4,4^FS^FO20,130^BCN,50,Y,N,N^FD" + "PRESSE-TEST" + "^FS^XZ\n"), nil
	case "epl":
		return []byte("\r\nN\r\nq400\r\nQ200,24\r\nA20,20,0,4,1,1,N,\"" + t + "\"\r\nA20,70,0,3,1,1,N,\"" + l +
			"\"\r\nLO20,110,360,4\r\nB20,130,0,1,2,4,50,B,\"PRESSE-TEST\"\r\nP1\r\n"), nil
	}
	return nil, fmt.Errorf("langage d'étiquette inconnu : %q", lang)
}
