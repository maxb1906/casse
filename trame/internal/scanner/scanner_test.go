package scanner

import (
	"strings"
	"testing"
)

func TestSimulateClassic(t *testing.T) {
	// Lecteur QWERTY US, poste AZERTY belge : le cas quotidien en pharmacie.
	got := Simulate("A1M", Layouts["us"], Layouts["be"], false)
	if got != "Q&?" {
		t.Fatalf("%q", got)
	}
	if Simulate("AQWZM-1290.ay/", Layouts["be"], Layouts["be"], false) != "AQWZM-1290.ay/" {
		t.Fatal("même disposition")
	}
}

func TestAnalyze(t *testing.T) {
	ref := DefaultReference
	recv := Simulate(ref, Layouts["us"], Layouts["be"], false) + "\r\n"
	d := Analyze(ref, recv, "be")
	if d.Kind != "layout" || d.Best.Scanner != "us" || d.Best.PC != "be" {
		t.Fatalf("%+v", d)
	}
	// Sans connaître la disposition du poste.
	d = Analyze(ref, Simulate(ref, Layouts["us"], Layouts["fr"], false), "")
	if d.Kind != "layout" || d.Best.Scanner != "us" || (d.Best.PC != "fr" && d.Best.PC != "be") {
		t.Fatalf("%+v", d)
	}
	if d := Analyze(ref, ref+"\r", "be"); !d.Match || d.Kind != "ok" {
		t.Fatal(d)
	}
	if d := Analyze(ref, "]C1"+ref, "be"); d.Kind != "extra" || d.Prefix != "]C1" {
		t.Fatal(d)
	}
	if d := Analyze(ref, Simulate(ref, Layouts["be"], Layouts["be"], true), "be"); d.Kind != "capslock" {
		t.Fatalf("%+v", d)
	}
	if d := Analyze(ref, "AQWZM-120.ay", "be"); d.Kind != "dropped" || d.Missing != 2 {
		t.Fatalf("%+v", d)
	}
	// Lecture partiellement altérée : disposition probable.
	if d := Analyze(ref, "QAZWM)&é)à:qy=", "be"); d.Kind != "layout" || !d.Probable || d.Best.Scanner != "us" {
		t.Fatalf("%+v", d)
	}
	if d := Analyze(ref, "", "be"); d.Kind != "empty" {
		t.Fatal(d)
	}
	if LayoutByKLID("0000080C").ID != "be" || LayoutByKLID("00000813").ID != "be" || LayoutByKLID("99999999") != nil {
		t.Fatal("KLID")
	}
}

func TestCode128(t *testing.T) {
	for i, p := range code128 {
		sum := 0
		for _, c := range p {
			sum += int(c - '0')
		}
		want := 11
		if i == stop {
			want = 13
		}
		if sum != want {
			t.Fatalf("motif %d : %d modules", i, sum)
		}
	}
	seen := map[string]bool{}
	for _, p := range code128 {
		if seen[p] {
			t.Fatalf("motif dupliqué %s", p)
		}
		seen[p] = true
	}
	w, err := Code128B(DefaultReference)
	if err != nil {
		t.Fatal(err)
	}
	if s, err := DecodeWidths(w); err != nil || s != DefaultReference {
		t.Fatal(s, err)
	}
	svg, _ := SVG("PJJ123C", 2, 60)
	if !strings.HasPrefix(svg, "<svg") || strings.Count(svg, "<rect") < 20 {
		t.Fatal("svg")
	}
	if _, err := Code128B("é"); err == nil {
		t.Fatal("non ASCII accepté")
	}
}
