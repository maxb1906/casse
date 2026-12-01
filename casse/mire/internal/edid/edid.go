// Package edid décode les EDID des écrans : bloc de base EDID 1.3/1.4
// (VESA E-EDID A2), extensions CTA-861 (audio, vidéo, HDMI, HDR) et
// DisplayID 1.x/2.0, et repère les EDID corrompus ou génériques
// (adaptateurs, KVM, prolongateurs). Pur Go, testé sur un corpus réel.
package edid

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Timing est un mode d'affichage.
type Timing struct {
	HActive     int     `json:"h_active"`
	VActive     int     `json:"v_active"`
	Refresh     float64 `json:"refresh_hz"`
	PixelClockK int     `json:"pixel_clock_khz,omitempty"`
	HTotal      int     `json:"h_total,omitempty"`
	VTotal      int     `json:"v_total,omitempty"`
	Interlaced  bool    `json:"interlaced,omitempty"`
	WidthMM     int     `json:"width_mm,omitempty"`
	HeightMM    int     `json:"height_mm,omitempty"`
	Source      string  `json:"source"` // established, standard, dtd, cta-vic, cta-dtd, displayid
	Preferred   bool    `json:"preferred,omitempty"`
	Native      bool    `json:"native,omitempty"`
	VIC         int     `json:"vic,omitempty"`
}

// String rend « 1920x1080 @ 60 Hz ».
func (t Timing) String() string {
	i := ""
	if t.Interlaced {
		i = "i"
	}
	return fmt.Sprintf("%dx%d%s @ %s Hz", t.HActive, t.VActive, i, trimFloat(t.Refresh))
}

func trimFloat(f float64) string {
	s := fmt.Sprintf("%.2f", f)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

// Chroma est un point de chromaticité CIE 1931.
type Chroma struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// RangeLimits est le descripteur de limites (0xFD).
type RangeLimits struct {
	MinVHz       int `json:"min_v_hz"`
	MaxVHz       int `json:"max_v_hz"`
	MinHKHz      int `json:"min_h_khz"`
	MaxHKHz      int `json:"max_h_khz"`
	MaxPixClkMHz int `json:"max_pixel_clock_mhz"`
}

// SAD est un descripteur audio court CTA.
type SAD struct {
	Format   string `json:"format"`
	Channels int    `json:"channels"`
	RatesKHz []float64 `json:"rates_khz"`
}

// HDMI est le bloc spécifique HDMI 1.4 (OUI 00-0C-03).
type HDMI struct {
	PhysicalAddress string `json:"physical_address"`
	MaxTMDSMHz      int    `json:"max_tmds_mhz,omitempty"`
	DeepColor30     bool   `json:"deep_color_30"`
	DeepColor36     bool   `json:"deep_color_36"`
	DeepColor48     bool   `json:"deep_color_48"`
}

// HDMIForum est le bloc HDMI Forum (OUI C4-5D-D8, HDMI 2.x).
type HDMIForum struct {
	Version        int  `json:"version"`
	MaxTMDSRateMHz int  `json:"max_tmds_rate_mhz"`
	SCDC           bool `json:"scdc"`
	MaxFRLGbps     int  `json:"max_frl_gbps,omitempty"`
}

// HDR est le bloc de métadonnées HDR statiques.
type HDR struct {
	EOTFs       []string `json:"eotfs"` // sdr, hdr-traditional, pq (ST 2084), hlg
	MaxLumCode  int      `json:"max_lum_code,omitempty"`
	MaxLum      float64  `json:"max_lum_cdm2,omitempty"`
	MaxFALLCode int      `json:"max_fall_code,omitempty"`
	MaxFALL     float64  `json:"max_fall_cdm2,omitempty"`
	MinLumCode  int      `json:"min_lum_code,omitempty"`
	MinLum      float64  `json:"min_lum_cdm2,omitempty"`
}

// CTA est l'extension CTA-861.
type CTA struct {
	Revision    int        `json:"revision"`
	Underscan   bool       `json:"underscan"`
	BasicAudio  bool       `json:"basic_audio"`
	YCbCr444    bool       `json:"ycbcr444"`
	YCbCr422    bool       `json:"ycbcr422"`
	NativeDTDs  int        `json:"native_dtds"`
	VICs        []int      `json:"vics"`
	Audio       []SAD      `json:"audio,omitempty"`
	HDMI        *HDMI      `json:"hdmi,omitempty"`
	HDMIForum   *HDMIForum `json:"hdmi_forum,omitempty"`
	Colorimetry []string   `json:"colorimetry,omitempty"`
	HDR         *HDR       `json:"hdr,omitempty"`
	Y420VICs    []int      `json:"y420_vics,omitempty"`
	VendorOUIs  []string   `json:"vendor_ouis,omitempty"`
}

// DisplayID est une extension DisplayID.
type DisplayID struct {
	Version     string `json:"version"`
	ProductType int    `json:"product_type"`
	Tiled       bool   `json:"tiled,omitempty"`
	TilesH      int    `json:"tiles_h,omitempty"`
	TilesV      int    `json:"tiles_v,omitempty"`
}

// Block résume un bloc de l'EDID.
type Block struct {
	Index      int    `json:"index"`
	Tag        byte   `json:"tag"`
	Name       string `json:"name"`
	ChecksumOK bool   `json:"checksum_ok"`
}

// EDID est un EDID décodé.
type EDID struct {
	Raw             []byte        `json:"-"`
	Hex             string        `json:"hex"`
	Version         string        `json:"version"`
	Manufacturer    string        `json:"manufacturer"`
	ProductCode     uint16        `json:"product_code"`
	SerialNumber    uint32        `json:"serial_number,omitempty"`
	SerialText      string        `json:"serial_text,omitempty"`
	Name            string        `json:"name,omitempty"`
	Text            []string      `json:"text,omitempty"`
	Week            int           `json:"week,omitempty"`
	Year            int           `json:"year"`
	ModelYear       bool          `json:"model_year,omitempty"`
	Digital         bool          `json:"digital"`
	BitsPerColor    int           `json:"bits_per_color,omitempty"`
	Interface       string        `json:"interface,omitempty"`
	WidthCM         int           `json:"width_cm"`
	HeightCM        int           `json:"height_cm"`
	Gamma           float64       `json:"gamma,omitempty"`
	DPMS            []string      `json:"dpms,omitempty"`
	ColorFormats    []string      `json:"color_formats,omitempty"`
	SRGBDefault     bool          `json:"srgb_default"`
	PreferredNative bool          `json:"preferred_native"`
	Continuous      bool          `json:"continuous_frequency"`
	Red             Chroma        `json:"red"`
	Green           Chroma        `json:"green"`
	Blue            Chroma        `json:"blue"`
	White           Chroma        `json:"white"`
	Timings         []Timing      `json:"timings"`
	Range           *RangeLimits  `json:"range,omitempty"`
	Extensions      int           `json:"extensions"`
	Blocks          []Block       `json:"blocks"`
	CTA             *CTA          `json:"cta,omitempty"`
	DisplayID       []DisplayID   `json:"displayid,omitempty"`
	Problems        []string      `json:"problems,omitempty"`
}

var header = []byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00}

// ErrTooShort signale un EDID de moins de 128 octets.
var ErrTooShort = errors.New("EDID trop court (moins de 128 octets)")

func checksum(b []byte) bool {
	var s byte
	for _, x := range b {
		s += x
	}
	return s == 0
}

// Parse décode un EDID complet (bloc de base + extensions). Les erreurs
// non fatales (somme de contrôle, extension inconnue) sont listées dans Problems.
func Parse(raw []byte) (*EDID, error) {
	if len(raw) < 128 {
		return nil, ErrTooShort
	}
	e := &EDID{Raw: raw, Hex: fmt.Sprintf("%x", raw)}
	b := raw[:128]
	if !bytes.Equal(b[:8], header) {
		e.Problems = append(e.Problems, "header")
	}
	e.Blocks = append(e.Blocks, Block{Index: 0, Tag: 0, Name: "base", ChecksumOK: checksum(b)})
	if !checksum(b) {
		e.Problems = append(e.Problems, "checksum")
	}
	m := binary.BigEndian.Uint16(b[8:])
	letters := []byte{byte(m>>10&0x1F) + 'A' - 1, byte(m>>5&0x1F) + 'A' - 1, byte(m&0x1F) + 'A' - 1}
	e.Manufacturer = string(letters)
	for _, l := range letters {
		if l < 'A' || l > 'Z' {
			e.Problems = append(e.Problems, "manufacturer")
			break
		}
	}
	e.ProductCode = binary.LittleEndian.Uint16(b[10:])
	e.SerialNumber = binary.LittleEndian.Uint32(b[12:])
	e.Version = fmt.Sprintf("%d.%d", b[18], b[19])
	week, year := int(b[16]), int(b[17])+1990
	if week == 0xFF {
		e.ModelYear, e.Year = true, year
	} else {
		e.Week, e.Year = week, year
	}
	if e.Year > time.Now().Year()+1 {
		e.Problems = append(e.Problems, "date")
	}
	v14 := b[18] == 1 && b[19] >= 4
	in := b[20]
	e.Digital = in&0x80 != 0
	if e.Digital && v14 {
		e.BitsPerColor = map[byte]int{1: 6, 2: 8, 3: 10, 4: 12, 5: 14, 6: 16}[(in>>4)&7]
		e.Interface = map[byte]string{1: "DVI", 2: "HDMI-a", 3: "HDMI-b", 4: "MDDI", 5: "DisplayPort"}[in&0x0F]
	}
	e.WidthCM, e.HeightCM = int(b[21]), int(b[22])
	if b[23] != 0xFF {
		e.Gamma = math.Round((float64(b[23])+100)/100*100) / 100
	}
	f := b[24]
	if f&0x80 != 0 {
		e.DPMS = append(e.DPMS, "standby")
	}
	if f&0x40 != 0 {
		e.DPMS = append(e.DPMS, "suspend")
	}
	if f&0x20 != 0 {
		e.DPMS = append(e.DPMS, "off")
	}
	if e.Digital && v14 {
		e.ColorFormats = [][]string{{"RGB444"}, {"RGB444", "YCbCr444"}, {"RGB444", "YCbCr422"}, {"RGB444", "YCbCr444", "YCbCr422"}}[(f>>3)&3]
	}
	e.SRGBDefault = f&0x04 != 0
	e.PreferredNative = f&0x02 != 0
	e.Continuous = v14 && f&0x01 != 0
	lo1, lo2 := b[25], b[26]
	ch := func(hi byte, lo byte) float64 { return math.Round(float64(int(hi)<<2|int(lo))/1024*10000) / 10000 }
	e.Red = Chroma{ch(b[27], lo1>>6&3), ch(b[28], lo1>>4&3)}
	e.Green = Chroma{ch(b[29], lo1>>2&3), ch(b[30], lo1&3)}
	e.Blue = Chroma{ch(b[31], lo2>>6&3), ch(b[32], lo2>>4&3)}
	e.White = Chroma{ch(b[33], lo2>>2&3), ch(b[34], lo2&3)}
	e.Timings = append(e.Timings, established(b[35], b[36], b[37])...)
	for i := 0; i < 8; i++ {
		if t, ok := standard(b[38+2*i], b[39+2*i], v14 || (b[18] == 1 && b[19] >= 3)); ok {
			e.Timings = append(e.Timings, t)
		}
	}
	for i := 0; i < 4; i++ {
		e.descriptor(b[54+18*i:72+18*i], i == 0)
	}
	e.Extensions = int(b[126])
	for i := 1; i <= e.Extensions; i++ {
		off := 128 * i
		if off+128 > len(raw) {
			e.Problems = append(e.Problems, "truncated")
			break
		}
		blk := raw[off : off+128]
		bl := Block{Index: i, Tag: blk[0], ChecksumOK: checksum(blk)}
		if !bl.ChecksumOK {
			e.Problems = append(e.Problems, fmt.Sprintf("checksum-block-%d", i))
		}
		switch blk[0] {
		case 0x02:
			bl.Name = "CTA-861"
			e.parseCTA(blk)
		case 0x70:
			bl.Name = "DisplayID"
			e.parseDisplayID(blk)
		case 0xF0:
			bl.Name = "block-map"
		default:
			bl.Name = fmt.Sprintf("unknown-0x%02x", blk[0])
		}
		e.Blocks = append(e.Blocks, bl)
	}
	if e.Generic() {
		e.Problems = append(e.Problems, "generic")
	}
	return e, nil
}

func established(a, b, c byte) []Timing {
	type m struct {
		bit  uint
		byt  int
		w, h int
		hz   float64
	}
	list := []m{{7, 0, 720, 400, 70}, {6, 0, 720, 400, 88}, {5, 0, 640, 480, 60}, {4, 0, 640, 480, 67}, {3, 0, 640, 480, 72}, {2, 0, 640, 480, 75},
		{1, 0, 800, 600, 56}, {0, 0, 800, 600, 60}, {7, 1, 800, 600, 72}, {6, 1, 800, 600, 75}, {5, 1, 832, 624, 75}, {4, 1, 1024, 768, 87},
		{3, 1, 1024, 768, 60}, {2, 1, 1024, 768, 70}, {1, 1, 1024, 768, 75}, {0, 1, 1280, 1024, 75}, {7, 2, 1152, 870, 75}}
	bs := []byte{a, b, c}
	var out []Timing
	for _, x := range list {
		if bs[x.byt]&(1<<x.bit) != 0 {
			out = append(out, Timing{HActive: x.w, VActive: x.h, Refresh: x.hz, Interlaced: x.w == 1024 && x.hz == 87, Source: "established"})
		}
	}
	return out
}

func standard(b1, b2 byte, v13 bool) (Timing, bool) {
	if (b1 == 0x01 && b2 == 0x01) || b1 == 0x00 {
		return Timing{}, false
	}
	w := (int(b1) + 31) * 8
	var h int
	switch b2 >> 6 {
	case 0:
		if v13 {
			h = w * 10 / 16
		} else {
			h = w
		}
	case 1:
		h = w * 3 / 4
	case 2:
		h = w * 4 / 5
	case 3:
		h = w * 9 / 16
	}
	return Timing{HActive: w, VActive: h, Refresh: float64(int(b2&0x3F) + 60), Source: "standard"}, true
}

// DTD décode un descripteur de synchronisation détaillé (18 octets).
func DTD(d []byte, source string) (Timing, bool) {
	clk := int(binary.LittleEndian.Uint16(d[0:])) * 10 // kHz
	if clk == 0 {
		return Timing{}, false
	}
	ha := int(d[2]) | int(d[4]&0xF0)<<4
	hb := int(d[3]) | int(d[4]&0x0F)<<8
	va := int(d[5]) | int(d[7]&0xF0)<<4
	vb := int(d[6]) | int(d[7]&0x0F)<<8
	t := Timing{HActive: ha, VActive: va, PixelClockK: clk, HTotal: ha + hb, VTotal: va + vb, Source: source,
		WidthMM: int(d[12]) | int(d[14]&0xF0)<<4, HeightMM: int(d[13]) | int(d[14]&0x0F)<<8, Interlaced: d[17]&0x80 != 0}
	if t.HTotal > 0 && t.VTotal > 0 {
		r := float64(clk) * 1000 / float64(t.HTotal*t.VTotal)
		if t.Interlaced {
			r *= 2
		}
		t.Refresh = math.Round(r*1000) / 1000
	}
	return t, true
}

func text(d []byte) string {
	s := string(d)
	if i := strings.IndexByte(s, 0x0A); i >= 0 {
		s = s[:i]
	}
	return strings.TrimRight(strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7E {
			return -1
		}
		return r
	}, s)), " ")
}

func (e *EDID) descriptor(d []byte, first bool) {
	if d[0] != 0 || d[1] != 0 {
		if t, ok := DTD(d, "dtd"); ok {
			t.Preferred = first
			t.Native = first && (e.PreferredNative || e.Version == "1.3")
			e.Timings = append(e.Timings, t)
		}
		return
	}
	switch d[3] {
	case 0xFF:
		e.SerialText = text(d[5:])
	case 0xFE:
		if s := text(d[5:]); s != "" {
			e.Text = append(e.Text, s)
		}
	case 0xFC:
		// Certains écrans répartissent le nom sur plusieurs descripteurs ;
		// un descripteur vide n'efface jamais un nom déjà lu.
		if n := text(d[5:]); n != "" {
			if e.Name == "" {
				e.Name = n
			} else {
				e.Name += " " + n
			}
		}
	case 0xFD:
		r := &RangeLimits{MinVHz: int(d[5]), MaxVHz: int(d[6]), MinHKHz: int(d[7]), MaxHKHz: int(d[8]), MaxPixClkMHz: int(d[9]) * 10}
		fl := d[4]
		if e.Version != "1.4" {
			fl = 0 // décalages +255 : EDID 1.4 uniquement
		}
		if fl&0x01 != 0 {
			r.MinVHz += 255
		}
		if fl&0x02 != 0 {
			r.MaxVHz += 255
		}
		if fl&0x04 != 0 {
			r.MinHKHz += 255
		}
		if fl&0x08 != 0 {
			r.MaxHKHz += 255
		}
		e.Range = r
	case 0xFA:
		for i := 0; i < 6; i++ {
			if t, ok := standard(d[5+2*i], d[6+2*i], true); ok {
				e.Timings = append(e.Timings, t)
			}
		}
	}
}

// Generic indique un EDID générique typique d'un adaptateur, KVM ou
// prolongateur : nom absent ou générique, aucun numéro de série, et
// aucun mode supérieur à 1024x768.
func (e *EDID) Generic() bool {
	name := strings.ToLower(e.Name)
	genericName := name == "" || name == "monitor" || name == "lcd" || name == "hdmi" || name == "generic" || name == "default" ||
		strings.Contains(name, "kvm") || strings.Contains(name, "generic") || strings.Contains(name, "converter") || strings.Contains(name, "extender")
	maxW := 0
	for _, t := range e.Timings {
		maxW = max(maxW, t.HActive)
	}
	return genericName && e.SerialNumber == 0 && e.SerialText == "" && maxW <= 1024
}

// Native renvoie le mode natif (premier DTD préféré, ou le plus grand).
func (e *EDID) Native() (Timing, bool) {
	for _, t := range e.Timings {
		if t.Preferred {
			return t, true
		}
	}
	best, ok := Timing{}, false
	for _, t := range e.Timings {
		if t.HActive*t.VActive > best.HActive*best.VActive {
			best, ok = t, true
		}
	}
	return best, ok
}

// MaxRefreshAt renvoie la fréquence maximale annoncée à une résolution
// donnée (tous blocs confondus, limites de plage comprises si continues).
func (e *EDID) MaxRefreshAt(w, h int) float64 {
	m := 0.0
	for _, t := range e.Timings {
		if t.HActive == w && t.VActive == h && !t.Interlaced && t.Refresh > m {
			m = t.Refresh
		}
	}
	return m
}

// DiagonalInches renvoie la diagonale (taille d'image du DTD natif en mm,
// sinon taille en cm du bloc de base).
func (e *EDID) DiagonalInches() float64 {
	if n, ok := e.Native(); ok && n.WidthMM > 0 && n.HeightMM > 0 {
		return math.Round(math.Hypot(float64(n.WidthMM), float64(n.HeightMM))/25.4*10) / 10
	}
	if e.WidthCM > 0 && e.HeightCM > 0 {
		return math.Round(math.Hypot(float64(e.WidthCM), float64(e.HeightCM))/2.54*10) / 10
	}
	return 0
}
