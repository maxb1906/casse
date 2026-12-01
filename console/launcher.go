package console

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// Sibling est un outil de la suite livré dans outils\ à côté de casse.exe.
type Sibling struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Section string `json:"section"` // diagnostic, office
	Path    string `json:"path"`
	Found   bool   `json:"found"`
	Version string `json:"version,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Size    int64  `json:"size,omitempty"`
}

// Catalog : les quatre outils de la suite.
var Catalog = []Sibling{
	{ID: "presse", Name: "Presse", Section: "diagnostic"},
	{ID: "trame", Name: "Trame", Section: "diagnostic"},
	{ID: "mire", Name: "Mire", Section: "diagnostic"},
	{ID: "feuillet", Name: "Feuillet", Section: "office"},
}

// exeDir renvoie le dossier de casse.exe (surchargeable pour les tests).
var exeDir = func() string {
	p, err := os.Executable()
	if err != nil {
		return "."
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Dir(p)
}

// ToolsDir est le sous-dossier des outils dans la disposition livrée
// (comme Établi et Géomètre) : casse.exe à la racine, outils\presse.exe…
const ToolsDir = "outils"

// FindSiblings cherche les outils dans outils\, puis à côté de la console
// (disposition à plat des versions antérieures).
func FindSiblings(dir string) []Sibling {
	out := make([]Sibling, 0, len(Catalog))
	for _, s := range Catalog {
		s.Path = filepath.Join(dir, ToolsDir, s.ID+".exe")
		for _, p := range []string{s.Path, filepath.Join(dir, s.ID+".exe")} {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				s.Path = p
				break
			}
		}
		if fi, err := os.Stat(s.Path); err == nil && !fi.IsDir() {
			s.Found, s.Size = true, fi.Size()
			if f, err := os.Open(s.Path); err == nil {
				h := sha256.New()
				var head bytes.Buffer
				_, _ = io.Copy(io.MultiWriter(h, &head), f)
				_ = f.Close()
				s.SHA256 = hex.EncodeToString(h.Sum(nil))
				s.Version = PEVersion(head.Bytes())
			}
		}
		out = append(out, s)
	}
	return out
}

// PEVersion lit la chaîne ProductVersion de la ressource VERSIONINFO
// (écrite par tools/winres), sans exécuter le programme. Plusieurs tables
// de chaînes peuvent exister : la version textuelle (« 1.0.0 ») est
// préférée à la forme numérique (« 1.0.0.0 »).
func PEVersion(b []byte) string {
	key := append(utf16le("ProductVersion"), 0, 0)
	var found []string
	for off := 0; off < len(b); {
		i := bytes.Index(b[off:], key)
		if i < 0 {
			break
		}
		j := off + i + len(key)
		for j+1 < len(b) && b[j] == 0 && b[j+1] == 0 { // alignement sur 32 bits
			j += 2
		}
		var u []uint16
		for ; j+1 < len(b) && len(u) < 64; j += 2 {
			c := uint16(b[j]) | uint16(b[j+1])<<8
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		if v := string(utf16.Decode(u)); v != "" {
			found = append(found, v)
		}
		off = j
	}
	for _, v := range found {
		if !numericVersion(v) {
			return v
		}
	}
	if len(found) > 0 {
		return found[0]
	}
	return ""
}

func numericVersion(v string) bool {
	if strings.Count(v, ".") != 3 {
		return false
	}
	return strings.Trim(v, "0123456789.") == ""
}

func utf16le(s string) []byte {
	var out []byte
	for _, c := range utf16.Encode([]rune(s)) {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

// ErrNotFound : l'outil n'est pas livré avec la console.
var ErrNotFound = errors.New("outil introuvable dans outils\\ (à côté de casse.exe)")

// Launch démarre un outil voisin (sans attendre sa fin).
func Launch(dir, id string, args ...string) (string, error) {
	for _, s := range FindSiblings(dir) {
		if s.ID != id {
			continue
		}
		if !s.Found {
			return s.Path, ErrNotFound
		}
		cmd := exec.Command(s.Path, args...)
		cmd.Dir = dir
		if err := cmd.Start(); err != nil {
			return s.Path, err
		}
		go func() { _ = cmd.Wait() }()
		return s.Path, nil
	}
	return "", ErrNotFound
}
