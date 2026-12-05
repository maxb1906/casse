// Package testpage génère les pages de diagnostic brutes de Presse, sans
// pilote : PCL 5, PCL XL (PCL 6), PostScript et texte. La page porte le nom
// du poste, l'IP source, l'horodatage, le langage et un motif de test, pour
// distinguer un problème de pilote/poste d'un problème d'imprimante/réseau.
package testpage

import (
	"fmt"
	"github.com/maxb1906/casse/presse/internal/label"
	"strings"
	"time"
)

// Language est un langage d'impression.
type Language string

// Langages pris en charge.
const (
	PCL5  Language = "pcl5"
	PCLXL Language = "pclxl"
	PS    Language = "ps"
	Text  Language = "text"
	// Étiquettes : jamais choisies automatiquement (--language zpl|epl).
	ZPL Language = "zpl"
	EPL Language = "epl"
)

// Languages liste les langages dans l'ordre de préférence.
var Languages = []Language{PS, PCLXL, PCL5, Text}

// MimeType renvoie le type MIME IPP.
func (l Language) MimeType() string {
	return map[Language]string{PCL5: "application/vnd.hp-PCL", PCLXL: "application/vnd.hp-PCLXL", PS: "application/postscript", Text: "text/plain",
		ZPL: "application/octet-stream", EPL: "application/octet-stream"}[l]
}

// PJLName renvoie le nom PJL (ENTER LANGUAGE).
func (l Language) PJLName() string {
	return map[Language]string{PCL5: "PCL", PCLXL: "PCLXL", PS: "POSTSCRIPT"}[l]
}

// Valid indique si le langage est connu.
func (l Language) Valid() bool { return l.MimeType() != "" }

// Info est le contenu identifiant la page.
type Info struct {
	Host     string
	User     string
	SourceIP string
	Target   string // imprimante visée (IP, file)
	Protocol string // 9100, ipp, lpd
	Time     time.Time
	Version  string
	Title    string // « Page de diagnostic Presse » localisé
	Lines    []string
}

func (in Info) lines(lang Language) []string {
	l := []string{
		in.Title,
		"",
		"Poste / Werkpost / Host : " + in.Host,
		"Utilisateur / Gebruiker / User : " + in.User,
		"IP source : " + in.SourceIP,
		"Imprimante / Printer : " + in.Target,
		"Protocole / Protocol : " + in.Protocol,
		"Langage / Taal / Language : " + strings.ToUpper(string(lang)),
		"Date : " + in.Time.Format("2006-01-02 15:04:05 MST"),
		"Presse " + in.Version,
		"",
	}
	l = append(l, in.Lines...)
	l = append(l, "", "ABCDEFGHIJKLMNOPQRSTUVWXYZ abcdefghijklmnopqrstuvwxyz 0123456789",
		"Si cette page est lisible, l'imprimante et le réseau fonctionnent :",
		"un échec d'impression depuis les applications vient du pilote ou du poste.")
	return l
}

// ascii remplace les caractères hors ASCII (polices résidentes : jeu limité).
func ascii(s string) string {
	r := strings.NewReplacer("é", "e", "è", "e", "ê", "e", "à", "a", "â", "a", "ç", "c", "ô", "o", "î", "i", "ù", "u", "û", "u", "É", "E", "’", "'", "—", "-", "·", "-")
	s = r.Replace(s)
	return strings.Map(func(c rune) rune {
		if c < 0x20 || c > 0x7e {
			return '?'
		}
		return c
	}, s)
}

// Generate produit le flux du langage demandé. withPJL enveloppe le flux
// dans un travail PJL (à utiliser pour le port 9100 et LPD).
func Generate(lang Language, in Info, withPJL bool) ([]byte, error) {
	var body []byte
	switch lang {
	case PCL5:
		body = pcl5(in)
	case PCLXL:
		body = pclxl(in)
	case PS:
		body = postscript(in)
	case Text:
		body = text(in)
	case ZPL, EPL:
		// Étiquette ≈ 50 × 25 mm, sans PJL (non compris par les imprimantes d'étiquettes).
		return label.TestLabel(string(lang), in.Title, ascii(in.Host+" "+in.SourceIP+" "+in.Time.Format("2006-01-02 15:04")))
	default:
		return nil, fmt.Errorf("langage inconnu : %s", lang)
	}
	if !withPJL || lang == Text {
		return body, nil
	}
	var b strings.Builder
	b.WriteString("\x1b%-12345X@PJL\r\n")
	fmt.Fprintf(&b, "@PJL JOB NAME=\"%s\"\r\n", ascii(in.Title))
	fmt.Fprintf(&b, "@PJL ENTER LANGUAGE=%s\r\n", lang.PJLName())
	out := append([]byte(b.String()), body...)
	out = append(out, []byte("\x1b%-12345X@PJL EOJ\r\n\x1b%-12345X")...)
	return out, nil
}

func text(in Info) []byte {
	var b strings.Builder
	for _, l := range in.lines(Text) {
		b.WriteString(l + "\r\n")
	}
	b.WriteString("\r\n")
	for i := 0; i < 4; i++ {
		b.WriteString(strings.Repeat("#.", 38) + "\r\n")
	}
	b.WriteString("\f")
	return []byte(b.String())
}

func pcl5(in Info) []byte {
	var b strings.Builder
	b.WriteString("\x1bE")                   // réinitialisation
	b.WriteString("\x1b&l26A")               // A4
	b.WriteString("\x1b&l0O")                // portrait
	b.WriteString("\x1b&u600D")              // unités 600 dpi
	b.WriteString("\x1b(19U")                // jeu Windows Latin 1
	b.WriteString("\x1b(s0p12h10v0s3b4099T") // Courier gras 12 cpi
	y := 300
	for i, l := range in.lines(PCL5) {
		if i == 1 {
			b.WriteString("\x1b(s0b4099T")
		}
		fmt.Fprintf(&b, "\x1b*p300x%dY%s", y, ascii(l))
		y += 100
	}
	// Motif : gamme de gris (remplissage par motif d'ombrage) et grille.
	y += 100
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&b, "\x1b*p%dx%dY\x1b*c450a300b%dg2P", 300+i*500, y, (i+1)*12)
	}
	y += 400
	for i := 0; i <= 10; i++ {
		fmt.Fprintf(&b, "\x1b*p300x%dY\x1b*c4000a4b0P", y+i*150)
		fmt.Fprintf(&b, "\x1b*p%dx%dY\x1b*c4a1500b0P", 300+i*400, y)
	}
	b.WriteString("\x1bE")
	return []byte(b.String())
}

func psString(s string) string {
	return "(" + strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(ascii(s)) + ")"
}

func postscript(in Info) []byte {
	var b strings.Builder
	b.WriteString("%!PS-Adobe-3.0\n%%Title: " + ascii(in.Title) + "\n%%Creator: Presse " + in.Version + "\n%%Pages: 1\n%%BoundingBox: 0 0 595 842\n%%EndComments\n")
	b.WriteString("%%Page: 1 1\n/Helvetica-Bold findfont 18 scalefont setfont\n")
	y := 780
	for i, l := range in.lines(PS) {
		if i == 1 {
			b.WriteString("/Courier findfont 10 scalefont setfont\n")
		}
		fmt.Fprintf(&b, "50 %d moveto %s show\n", y, psString(l))
		y -= 16
		if i == 0 {
			y -= 8
		}
	}
	y -= 20
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&b, "%.1f setgray %d %d 45 40 rectfill\n", float64(i)/10, 50+i*48, y-40)
	}
	b.WriteString("0 setgray\n")
	y -= 70
	for i := 0; i <= 10; i++ {
		fmt.Fprintf(&b, "50 %d moveto 545 %d lineto stroke\n", y-i*20, y-i*20)
		fmt.Fprintf(&b, "%d %d moveto %d %d lineto stroke\n", 50+i*49, y, 50+i*49, y-200)
	}
	b.WriteString("1 0 0 setrgbcolor 60 60 80 40 rectfill 0 1 0 setrgbcolor 150 60 80 40 rectfill 0 0 1 setrgbcolor 240 60 80 40 rectfill\n")
	b.WriteString("showpage\n%%EOF\n")
	return []byte(b.String())
}
