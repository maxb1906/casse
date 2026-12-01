package mire

import (
	"math"

	"github.com/maxb1906/casse/mire/internal/edid"
)

// Vendor renvoie le nom courant d'un identifiant PNP fréquent.
func Vendor(id string) string {
	return map[string]string{"DEL": "Dell", "GSM": "LG", "SAM": "Samsung", "SEC": "Samsung", "ACR": "Acer", "AUS": "ASUS", "ACI": "ASUS",
		"HWP": "HP", "HPN": "HP", "PHL": "Philips", "BNQ": "BenQ", "AOC": "AOC", "LEN": "Lenovo", "IVM": "Iiyama", "VSC": "ViewSonic",
		"MSI": "MSI", "AUO": "AU Optronics", "BOE": "BOE", "LGD": "LG Display", "SHP": "Sharp", "NEC": "NEC", "EIZ": "EIZO", "ENC": "EIZO",
		"FUS": "Fujitsu", "APP": "Apple", "SNY": "Sony", "CMN": "Chimei Innolux", "MS_": "Microsoft", "HKC": "HKC", "GBT": "Gigabyte",
		"XMI": "Xiaomi", "HSD": "HannStar", "IVO": "InfoVision", "CSO": "CSOT", "NCP": "Nanjing CEC Panda", "LTM": "Lontium"}[id]
}

// GamutCoverageSRGB estime la part du triangle sRGB couverte par le gamut
// déclaré (intersection des triangles dans le plan xy CIE 1931, en %).
func GamutCoverageSRGB(e *edid.EDID) int {
	srgb := [][2]float64{{0.64, 0.33}, {0.30, 0.60}, {0.15, 0.06}}
	g := [][2]float64{{e.Red.X, e.Red.Y}, {e.Green.X, e.Green.Y}, {e.Blue.X, e.Blue.Y}}
	if area(g) == 0 {
		return 0
	}
	inter := clip(srgb, g)
	return int(math.Round(math.Min(100, area(inter)/area(srgb)*100)))
}

func area(p [][2]float64) float64 {
	a := 0.0
	for i := range p {
		j := (i + 1) % len(p)
		a += p[i][0]*p[j][1] - p[j][0]*p[i][1]
	}
	return math.Abs(a) / 2
}

// clip : algorithme de Sutherland-Hodgman (subject découpé par clipper convexe).
func clip(subject, clipper [][2]float64) [][2]float64 {
	orient := 1.0
	if (clipper[1][0]-clipper[0][0])*(clipper[2][1]-clipper[0][1])-(clipper[1][1]-clipper[0][1])*(clipper[2][0]-clipper[0][0]) < 0 {
		orient = -1
	}
	inside := func(p, a, b [2]float64) bool {
		return orient*((b[0]-a[0])*(p[1]-a[1])-(b[1]-a[1])*(p[0]-a[0])) >= 0
	}
	inter := func(p1, p2, a, b [2]float64) [2]float64 {
		a1, b1 := p2[1]-p1[1], p1[0]-p2[0]
		c1 := a1*p1[0] + b1*p1[1]
		a2, b2 := b[1]-a[1], a[0]-b[0]
		c2 := a2*a[0] + b2*a[1]
		d := a1*b2 - a2*b1
		if d == 0 {
			return p1
		}
		return [2]float64{(b2*c1 - b1*c2) / d, (a1*c2 - a2*c1) / d}
	}
	out := subject
	for i := range clipper {
		a, b := clipper[i], clipper[(i+1)%len(clipper)]
		in := out
		out = nil
		for j := range in {
			cur, prev := in[j], in[(j+len(in)-1)%len(in)]
			if inside(cur, a, b) {
				if !inside(prev, a, b) {
					out = append(out, inter(prev, cur, a, b))
				}
				out = append(out, cur)
			} else if inside(prev, a, b) {
				out = append(out, inter(prev, cur, a, b))
			}
		}
		if len(out) == 0 {
			return nil
		}
	}
	return out
}
