package edid

import (
	"math"
	"testing"
)

func TestCorruptAndGeneric(t *testing.T) {
	raw, _ := loadCorpus(t, "testdata/corpus/Digital_Goldstar_GSM5B9A_8CB5D1473060.txt")
	e, err := Parse(raw)
	if err != nil || len(e.Problems) != 0 {
		t.Fatal(err, e.Problems)
	}
	if n, _ := e.Native(); n.HActive != 3840 {
		t.Fatal(n)
	}
	if e.MaxRefreshAt(3840, 2160) < 143.9 || e.CTA.HDR == nil || e.DiagonalInches() < 27 || e.DiagonalInches() > 27.7 {
		t.Fatalf("max %v diag %v", e.MaxRefreshAt(3840, 2160), e.DiagonalInches())
	}
	bad := append([]byte(nil), raw...)
	bad[20] ^= 0xFF // altère le bloc de base
	bad[0] = 0x12
	e2, _ := Parse(bad)
	if !contains(e2.Problems, "checksum") || !contains(e2.Problems, "header") {
		t.Fatal(e2.Problems)
	}
	if _, err := Parse(raw[:100]); err == nil {
		t.Fatal("EDID tronqué accepté")
	}
	short := append([]byte(nil), raw[:128]...)
	e3, _ := Parse(short) // extension annoncée mais absente
	if !contains(e3.Problems, "truncated") {
		t.Fatal(e3.Problems)
	}
}

func TestGenericAdapterEDID(t *testing.T) {
	// EDID minimal typique d'un adaptateur/KVM : nom « LCD », sans série, 1024x768 max.
	b := make([]byte, 128)
	copy(b, header)
	b[8], b[9] = 0x04, 0x43 // « ABC »
	b[18], b[19] = 1, 3
	b[20] = 0x80
	b[36] = 0x08 // 1024x768@60
	b[38], b[39] = 1, 1
	for i := 40; i < 54; i += 2 {
		b[i], b[i+1] = 1, 1
	}
	d := b[54:]
	d[3] = 0xFC
	copy(d[5:], "LCD\n")
	var s byte
	for _, x := range b[:127] {
		s += x
	}
	b[127] = -s
	e, err := Parse(b)
	if err != nil || !e.Generic() || !contains(e.Problems, "generic") || e.Manufacturer != "ABC" {
		t.Fatalf("%v %+v", err, e)
	}
}

func TestLuminance(t *testing.T) {
	if math.Abs(LumMax(115)-603.666) > 0.01 || math.Abs(LumMax(96)-400) > 0.001 {
		t.Fatal(LumMax(115))
	}
	if v, ok := VIC(97); !ok || v.HActive != 3840 || v.Refresh != 60 {
		t.Fatal(v)
	}
}
