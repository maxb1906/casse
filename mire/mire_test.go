package mire

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/casse/mire/internal/edid"
	"github.com/maxb1906/casse/pkg/app"
	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
)

func corpusRaw(t *testing.T, name string) []byte {
	b, err := os.ReadFile("internal/edid/testdata/corpus/" + name)
	if err != nil {
		t.Fatal(err)
	}
	h, _, _ := strings.Cut(string(b), "----------------")
	var raw []byte
	for _, l := range strings.Split(h, "\n") {
		if x, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(l), " ", "")); err == nil {
			raw = append(raw, x...)
		}
	}
	return raw[:(1+int(raw[126]))*128]
}

func env(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", "")
}

func TestCLIEDID(t *testing.T) {
	env(t)
	raw := corpusRaw(t, "Digital_Goldstar_GSM5B9A_8CB5D1473060.txt")
	dir := t.TempDir()
	bin := filepath.Join(dir, "lg.bin")
	_ = os.WriteFile(bin, raw, 0o600)
	txt := filepath.Join(dir, "lg.txt")
	var sb strings.Builder
	for i := 0; i < len(raw); i += 16 {
		sb.WriteString(hex.EncodeToString(raw[i:i+8]) + " " + hex.EncodeToString(raw[i+8:i+16]) + "\n")
	}
	_ = os.WriteFile(txt, []byte(sb.String()), 0o600)
	for _, p := range []string{bin, txt} {
		var out, errb bytes.Buffer
		jp := filepath.Join(dir, "r.json")
		code := app.RunCLI(Tool(), []string{"edid", p, "--json", jp, "--lang", "fr"}, nil, &out, &errb)
		if code != report.ExitOK {
			t.Fatalf("%s : %d %s", p, code, errb.String())
		}
		f, _ := os.Open(jp)
		r, err := report.Parse(f)
		f.Close()
		if err != nil || r.Findings[0].Code != "mire.edid.valid" || !strings.Contains(r.Findings[0].Title, "27GN950") {
			t.Fatalf("%+v", r.Findings)
		}
		s := r.Sections[0]
		found := false
		for _, kv := range s.KV {
			if strings.Contains(kv[1], "3840x2160 @ 60") {
				found = true
			}
		}
		if !found {
			t.Fatalf("mode natif absent: %+v", s.KV)
		}
	}
}

func TestBridgeDecodeAndGamut(t *testing.T) {
	env(t)
	raw := corpusRaw(t, "Digital_Dell_DEL4148_5ED10A594046.txt")
	b := app.NewBridge(Tool(), nil, nil)
	t.Cleanup(func() { _ = b.Close() })
	args, _ := json.Marshal(map[string]string{"text": hex.EncodeToString(raw)})
	res, err := b.CallJSON(context.Background(), "edid.decode", string(args))
	if err != nil || !strings.Contains(res, "DELL U2419H") {
		t.Fatal(err)
	}
	e, _ := edid.Parse(raw)
	if c := GamutCoverageSRGB(e); c < 85 || c > 100 {
		t.Fatalf("couverture sRGB %d", c)
	}
	if _, err := ParseEDIDInput([]byte("pas un edid")); err == nil {
		t.Fatal("entrée invalide acceptée")
	}
}

func TestLocales(t *testing.T) {
	if m := i18n.Default.Missing(); len(m) > 0 {
		t.Fatal(m)
	}
	if m := i18n.Default.FormatMismatch(); len(m) > 0 {
		t.Fatal(m)
	}
}
