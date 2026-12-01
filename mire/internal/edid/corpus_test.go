package edid

import (
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// loadCorpus renvoie l'EDID brut et la sortie edid-decode d'un fichier du corpus.
func loadCorpus(t *testing.T, path string) ([]byte, string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	hexPart, decode, _ := strings.Cut(s, "\n----------------")
	var raw []byte
	for _, l := range strings.Split(hexPart, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "edid-decode") {
			continue
		}
		h, err := hex.DecodeString(strings.ReplaceAll(l, " ", ""))
		if err != nil {
			continue
		}
		raw = append(raw, h...)
	}
	if len(raw) >= 128 {
		n := (1 + int(raw[126])) * 128
		if n <= len(raw) {
			raw = raw[:n]
		}
	}
	return raw, decode
}

func find(re, s string) []string { return regexp.MustCompile(re).FindStringSubmatch(s) }

// blockText renvoie les sections edid-decode des blocs réels (index ≤
// nombre d'extensions) : les fichiers du corpus contiennent l'EDID en double.
func blockText(decode, name string) []string {
	ext := 0
	if m := find(`Extension blocks: (\d+)`, decode); m != nil {
		ext, _ = strconv.Atoi(m[1])
	}
	var out []string
	for _, part := range strings.Split(decode, "\n----------------") {
		m := find(`Block (\d+), `, part)
		if m == nil {
			continue
		}
		if i, _ := strconv.Atoi(m[1]); i > ext {
			continue
		}
		if strings.Contains(part, name) {
			out = append(out, part)
		}
	}
	return out
}

type key struct{ w, h, hz int }

func TestCorpus(t *testing.T) {
	files, _ := filepath.Glob("testdata/corpus/*.txt")
	if len(files) < 100 {
		t.Fatalf("corpus incomplet : %d fichiers", len(files))
	}
	stats := map[string][2]int{} // champ → (vérifiés, échecs)
	check := func(field, file string, ok bool, msg string) {
		s := stats[field]
		s[0]++
		if !ok {
			s[1]++
			t.Errorf("%s : %s : %s", filepath.Base(file), field, msg)
		}
		stats[field] = s
	}
	for _, f := range files {
		raw, dec := loadCorpus(t, f)
		e, err := Parse(raw)
		if err != nil {
			t.Errorf("%s : %v", f, err)
			continue
		}
		if m := find(`Manufacturer: (\S+)`, dec); m != nil {
			check("manufacturer", f, e.Manufacturer == m[1], e.Manufacturer+" ≠ "+m[1])
		}
		if m := find(`Model: (\d+)`, dec); m != nil {
			check("model", f, strconv.Itoa(int(e.ProductCode)) == m[1], fmt.Sprint(e.ProductCode, " ≠ ", m[1]))
		}
		if m := find(`EDID Structure Version & Revision: (\S+)`, dec); m != nil {
			check("version", f, e.Version == m[1], e.Version)
		}
		if m := find(`Made in: week (\d+) of (\d+)`, dec); m != nil {
			check("date", f, strconv.Itoa(e.Week) == m[1] && strconv.Itoa(e.Year) == m[2], fmt.Sprint(e.Week, e.Year))
		} else if m := find(`Model year: (\d+)`, dec); m != nil {
			check("date", f, e.ModelYear && strconv.Itoa(e.Year) == m[1], fmt.Sprint(e.Year))
		}
		check("digital", f, e.Digital == strings.Contains(dec, "  Digital display"), fmt.Sprint(e.Digital))
		if m := find(`Bits per primary color channel: (\d+)`, dec); m != nil {
			check("bpc", f, strconv.Itoa(e.BitsPerColor) == m[1], fmt.Sprint(e.BitsPerColor))
		}
		for _, itf := range []string{"DisplayPort", "HDMI-a", "HDMI-b", "DVI"} {
			if strings.Contains(dec, "    "+itf+" interface") {
				check("interface", f, e.Interface == itf, e.Interface+" ≠ "+itf)
			}
		}
		if m := find(`Maximum image size: (\d+) cm x (\d+) cm`, dec); m != nil {
			check("size", f, strconv.Itoa(e.WidthCM) == m[1] && strconv.Itoa(e.HeightCM) == m[2], fmt.Sprint(e.WidthCM, e.HeightCM))
		}
		if m := find(`Gamma: (\d\.\d+)`, dec); m != nil {
			g, _ := strconv.ParseFloat(m[1], 64)
			check("gamma", f, math.Abs(e.Gamma-g) < 0.005, fmt.Sprint(e.Gamma))
		}
		if m := find(`Red  : (\d\.\d+), (\d\.\d+)`, dec); m != nil {
			x, _ := strconv.ParseFloat(m[1], 64)
			check("chroma", f, math.Abs(e.Red.X-x) < 0.0006, fmt.Sprint(e.Red))
		}
		if m := find(`Display Product Name: '([^']*)'`, dec); m != nil {
			check("name", f, e.Name == strings.TrimSpace(m[1]), e.Name+" ≠ "+m[1])
		}
		if m := find(`Extension blocks: (\d+)`, dec); m != nil {
			check("extensions", f, strconv.Itoa(e.Extensions) == m[1], fmt.Sprint(e.Extensions))
		}
		if m := find(`Monitor ranges \([^)]*\): (\d+)-(\d+) Hz V, (\d+)-(\d+) kHz H`, dec); m != nil {
			ok := e.Range != nil && strconv.Itoa(e.Range.MinVHz) == m[1] && strconv.Itoa(e.Range.MaxVHz) == m[2] &&
				strconv.Itoa(e.Range.MinHKHz) == m[3] && strconv.Itoa(e.Range.MaxHKHz) == m[4]
			check("range", f, ok, fmt.Sprintf("%+v", e.Range))
		}
		// Premier DTD du bloc de base.
		if m := find(`(?m)^    DTD 1: +(\d+)x(\d+)(i?) +([\d.]+) Hz`, blockText(dec, "Block 0")[0]); m != nil {
			var dtd *Timing
			for i := range e.Timings {
				if e.Timings[i].Source == "dtd" {
					dtd = &e.Timings[i]
					break
				}
			}
			hz, _ := strconv.ParseFloat(m[4], 64)
			ok := dtd != nil && strconv.Itoa(dtd.HActive) == m[1] && strconv.Itoa(dtd.VActive) == m[2] && (m[3] == "i" || math.Abs(dtd.Refresh-hz) < 0.01)
			check("dtd1", f, ok, fmt.Sprintf("%+v ≠ %v", dtd, m[1:]))
		}
		// VIC (ordre conservé).
		var want []int
		for _, b := range blockText(dec, "CTA-861 Extension Block") {
			if _, vdb, ok := strings.Cut(b, "  Video Data Block:\n"); ok {
				for _, l := range strings.Split(vdb, "\n") {
					m := find(`^    VIC +(\d+)`, l)
					if m == nil {
						break
					}
					v, _ := strconv.Atoi(m[1])
					want = append(want, v)
				}
			}
		}
		if len(want) > 0 {
			got := []int{}
			if e.CTA != nil {
				got = e.CTA.VICs
			}
			check("vics", f, fmt.Sprint(got) == fmt.Sprint(want), fmt.Sprint(got, " ≠ ", want))
		}
		if strings.Contains(dec, "SMPTE ST2084") {
			ok := e.CTA != nil && e.CTA.HDR != nil && contains(e.CTA.HDR.EOTFs, "pq")
			check("hdr-pq", f, ok, "PQ absent")
			if m := find(`Desired content max luminance: (\d+) \(([\d.]+) cd/m\^2\)`, dec); m != nil && ok {
				lum, _ := strconv.ParseFloat(m[2], 64)
				check("hdr-maxlum", f, math.Abs(e.CTA.HDR.MaxLum-lum) < 0.01, fmt.Sprint(e.CTA.HDR.MaxLum))
			}
			if m := find(`Desired content min luminance: (\d+) \(([\d.]+) cd/m\^2\)`, dec); m != nil && ok {
				lum, _ := strconv.ParseFloat(m[2], 64)
				check("hdr-minlum", f, math.Abs(e.CTA.HDR.MinLum-lum) < 0.001, fmt.Sprint(e.CTA.HDR.MinLum))
			}
		}
		if strings.Contains(dec, "Vendor-Specific Data Block (HDMI), OUI 00-0C-03") {
			ok := e.CTA != nil && e.CTA.HDMI != nil
			check("hdmi", f, ok, "VSDB HDMI absent")
			if m := find(`Source physical address: (\S+)`, dec); m != nil && ok {
				check("hdmi-pa", f, e.CTA.HDMI.PhysicalAddress == m[1], e.CTA.HDMI.PhysicalAddress)
			}
			if m := find(`Maximum TMDS clock: (\d+) MHz`, dec); m != nil && ok {
				check("hdmi-tmds", f, strconv.Itoa(e.CTA.HDMI.MaxTMDSMHz) == m[1], fmt.Sprint(e.CTA.HDMI.MaxTMDSMHz))
			}
		}
		if strings.Contains(dec, "Vendor-Specific Data Block (HDMI Forum), OUI C4-5D-D8") {
			check("hdmi-forum", f, e.CTA != nil && e.CTA.HDMIForum != nil, "HF-VSDB absent")
		}
		// DisplayID : timings détaillés.
		var dids []key
		for _, b := range blockText(dec, "DisplayID Extension Block") {
			for _, m := range regexp.MustCompile(`(?m)^    DTD: +(\d+)x(\d+)(i?) +([\d.]+) Hz`).FindAllStringSubmatch(b, -1) {
				w, _ := strconv.Atoi(m[1])
				h, _ := strconv.Atoi(m[2])
				hz, _ := strconv.ParseFloat(m[4], 64)
				dids = append(dids, key{w, h, int(math.Round(hz))})
			}
		}
		if len(dids) > 0 {
			var got []key
			for _, tm := range e.Timings {
				if tm.Source == "displayid" {
					got = append(got, key{tm.HActive, tm.VActive, int(math.Round(tm.Refresh))})
				}
			}
			sortKeys(got)
			sortKeys(dids)
			check("displayid", f, fmt.Sprint(got) == fmt.Sprint(dids), fmt.Sprint(got, " ≠ ", dids))
		}
		// Sommes de contrôle : edid-decode signale « (should be 0x..) ».
		bad := strings.Contains(dec, "should be 0x")
		check("checksum", f, bad == (len(e.Problems) > 0 && hasChecksum(e.Problems)), fmt.Sprint(e.Problems))
	}
	var fields []string
	for k := range stats {
		fields = append(fields, k)
	}
	sort.Strings(fields)
	for _, k := range fields {
		t.Logf("%-12s %4d vérifiés, %d écarts", k, stats[k][0], stats[k][1])
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func hasChecksum(p []string) bool {
	for _, x := range p {
		if strings.HasPrefix(x, "checksum") {
			return true
		}
	}
	return false
}

func sortKeys(k []key) {
	sort.Slice(k, func(i, j int) bool {
		if k[i].w != k[j].w {
			return k[i].w < k[j].w
		}
		if k[i].h != k[j].h {
			return k[i].h < k[j].h
		}
		return k[i].hz < k[j].hz
	})
}
