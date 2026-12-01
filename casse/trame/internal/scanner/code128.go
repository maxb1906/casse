package scanner

import (
	"errors"
	"fmt"
	"strings"
)

// Motifs Code 128 (largeurs barre/espace), valeurs 0 à 105, puis arrêt.
var code128 = []string{
	"212222", "222122", "222221", "121223", "121322", "131222", "122213", "122312", "132212", "221213",
	"221312", "231212", "112232", "122132", "122231", "113222", "123122", "123221", "223211", "221132",
	"221231", "213212", "223112", "312131", "311222", "321122", "321221", "312212", "322112", "322211",
	"212123", "212321", "232121", "111323", "131123", "131321", "112313", "132113", "132311", "211313",
	"231113", "231311", "112133", "112331", "132131", "113123", "113321", "133121", "313121", "211331",
	"231131", "213113", "213311", "213131", "311123", "311321", "331121", "312113", "312311", "332111",
	"314111", "221411", "431111", "111224", "111422", "121124", "121421", "141122", "141221", "112214",
	"112412", "122114", "122411", "142112", "142211", "241211", "221114", "413111", "241112", "134111",
	"111242", "121142", "121241", "114212", "124112", "124211", "411212", "421112", "421211", "212141",
	"214121", "412121", "111143", "111341", "131141", "114113", "114311", "411113", "411311", "113141",
	"114131", "311141", "411131", "211412", "211214", "211232", "2331112",
}

const startB, stop = 104, 106

// Code128B encode une chaîne ASCII imprimable (jeu B) et renvoie la suite
// des largeurs (barre, espace, barre…) avec start, contrôle et stop.
func Code128B(s string) ([]int, error) {
	vals := []int{startB}
	sum := startB
	for i, r := range s {
		if r < 32 || r > 126 {
			return nil, fmt.Errorf("caractère non encodable en Code 128 B : %q", r)
		}
		v := int(r) - 32
		vals = append(vals, v)
		sum += v * (i + 1)
	}
	vals = append(vals, sum%103, stop)
	var widths []int
	for _, v := range vals {
		for _, c := range code128[v] {
			widths = append(widths, int(c-'0'))
		}
	}
	return widths, nil
}

// DecodeWidths décode une suite de largeurs Code 128 B (contrôle compris).
func DecodeWidths(w []int) (string, error) {
	idx := map[string]int{}
	for i, p := range code128 {
		idx[p] = i
	}
	var vals []int
	for i := 0; i+6 <= len(w); i += 6 {
		var sb strings.Builder
		n := 6
		if i+7 == len(w) {
			n = 7
		}
		for _, x := range w[i : i+n] {
			sb.WriteByte(byte('0' + x))
		}
		v, ok := idx[sb.String()]
		if !ok {
			return "", errors.New("motif inconnu")
		}
		vals = append(vals, v)
		if v == stop {
			break
		}
	}
	if len(vals) < 3 || vals[0] != startB || vals[len(vals)-1] != stop {
		return "", errors.New("structure invalide")
	}
	data := vals[1 : len(vals)-2]
	sum := startB
	var sb strings.Builder
	for i, v := range data {
		sum += v * (i + 1)
		sb.WriteRune(rune(v + 32))
	}
	if sum%103 != vals[len(vals)-2] {
		return "", errors.New("clé de contrôle invalide")
	}
	return sb.String(), nil
}

// SVG rend le code-barres (zone de silence comprise), module en pixels.
func SVG(s string, module, height int) (string, error) {
	w, err := Code128B(s)
	if err != nil {
		return "", err
	}
	if module <= 0 {
		module = 2
	}
	total := 20
	for _, x := range w {
		total += x
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="#fff"/>`,
		total*module, height, total*module, height)
	x := 10 * module
	for i, bw := range w {
		if i%2 == 0 {
			fmt.Fprintf(&sb, `<rect x="%d" y="0" width="%d" height="%d" fill="#000"/>`, x, bw*module, height)
		}
		x += bw * module
	}
	sb.WriteString("</svg>")
	return sb.String(), nil
}
