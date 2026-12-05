package testpage

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/testbench"
)

var info = Info{Host: "PC-ACCUEIL", User: "jdupont", SourceIP: "10.1.2.40", Target: "10.1.2.30", Protocol: "9100",
	Time: time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC), Version: "1.0.0", Title: "Page de diagnostic Presse (é)"}

func TestPJLEnvelope(t *testing.T) {
	for _, l := range []Language{PCL5, PCLXL, PS} {
		b, err := Generate(l, info, true)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if !strings.HasPrefix(s, "\x1b%-12345X@PJL\r\n") || !strings.Contains(s, "@PJL ENTER LANGUAGE="+l.PJLName()+"\r\n") ||
			!strings.HasSuffix(s, "\x1b%-12345X@PJL EOJ\r\n\x1b%-12345X") {
			t.Fatalf("%s : enveloppe PJL invalide", l)
		}
		if !bytes.Contains(b, []byte("PC-ACCUEIL")) || !bytes.Contains(b, []byte("10.1.2.40")) {
			t.Fatalf("%s : identification absente", l)
		}
	}
	if _, err := Generate("zzz", info, false); err == nil {
		t.Fatal("langage inconnu accepté")
	}
}

func TestPostScriptDSC(t *testing.T) {
	b, _ := Generate(PS, info, false)
	s := string(b)
	for _, want := range []string{"%!PS-Adobe-3.0\n", "%%Pages: 1", "%%Page: 1 1", "showpage", "%%EOF"} {
		if !strings.Contains(s, want) {
			t.Fatalf("manque %q", want)
		}
	}
	if strings.Count(s, "(") != strings.Count(s, ")") {
		t.Fatal("chaînes PS déséquilibrées")
	}
	if strings.ContainsAny(s, "é") {
		t.Fatal("caractère non ASCII")
	}
}

func TestPCL5(t *testing.T) {
	b, _ := Generate(PCL5, info, false)
	if !bytes.HasPrefix(b, []byte("\x1bE")) || !bytes.HasSuffix(b, []byte("\x1bE")) || !bytes.Contains(b, []byte("\x1b&l26A")) {
		t.Fatal("PCL5 mal formé")
	}
}

// Analyseur PCL XL minimal : vérifie que chaque attribut est bien typé et
// que la séquence d'opérateurs est valide (session, source, page imbriquées).
func TestPCLXLWellFormed(t *testing.T) {
	b, _ := Generate(PCLXL, info, false)
	hdr := []byte(") HP-PCL XL;2;0;")
	if !bytes.HasPrefix(b, hdr) {
		t.Fatal("en-tête")
	}
	i := bytes.IndexByte(b, '\n') + 1
	var ops []byte
	pending := 0
	for i < len(b) {
		tag := b[i]
		i++
		switch tag {
		case xlUbyte:
			i++
		case xlUint16:
			i += 2
		case xlReal32:
			i += 4
		case xlUint16XY, xlSint16XY:
			i += 4
		case xlUbyteArray:
			if b[i] != xlUint16 {
				t.Fatalf("longueur de tableau à %d", i)
			}
			n := int(binary.LittleEndian.Uint16(b[i+1:]))
			i += 3 + n
		default:
			if tag == xlAttr {
				t.Fatalf("attribut sans valeur à %d", i)
			}
			ops = append(ops, tag)
			pending = 0
			continue
		}
		if b[i] != xlAttr {
			t.Fatalf("valeur non suivie d'un identifiant d'attribut à %d", i)
		}
		i += 2
		pending++
	}
	if pending != 0 {
		t.Fatal("attributs sans opérateur final")
	}
	seq := fmt.Sprintf("% x", ops)
	if !strings.HasPrefix(seq, "41 48 43 6a 63 6f 6b a8") || !strings.HasSuffix(seq, "44 49 42") {
		t.Fatalf("séquence d'opérateurs: %s", seq)
	}
}

func TestSendTo9100(t *testing.T) {
	r, err := testbench.StartRaw("127.0.0.1:0", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, _ := Generate(PS, info, true)
	c, err := net.Dial("tcp", r.Addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write(b)
	_ = c.Close()
	time.Sleep(100 * time.Millisecond)
	if j := r.Jobs(); len(j) != 1 || !bytes.Equal(j[0], b) {
		t.Fatal("flux non reçu intact par l'écouteur 9100")
	}
}

func TestLabelLanguages(t *testing.T) {
	in := Info{Host: "PC-01", SourceIP: "10.0.0.5", Title: "Presse"}
	z, err := Generate(ZPL, in, true)
	if err != nil || !strings.HasPrefix(string(z), "^XA") || strings.Contains(string(z), "@PJL") || !strings.Contains(string(z), "PC-01") {
		t.Fatalf("%q %v", z, err)
	}
	e, err := Generate(EPL, in, true)
	if err != nil || !strings.Contains(string(e), "P1") {
		t.Fatalf("%q %v", e, err)
	}
	for _, l := range Languages {
		if l == ZPL || l == EPL {
			t.Fatal("langage d'étiquette dans le choix automatique")
		}
	}
}
