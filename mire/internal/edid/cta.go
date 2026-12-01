package edid

import (
	"encoding/binary"
	"fmt"
	"math"
)

var audioFormats = map[int]string{1: "LPCM", 2: "AC-3", 3: "MPEG-1", 4: "MP3", 5: "MPEG-2", 6: "AAC LC", 7: "DTS", 8: "ATRAC",
	9: "DSD", 10: "E-AC-3", 11: "DTS-HD", 12: "MAT (Dolby TrueHD)", 13: "DST", 14: "WMA Pro", 15: "Extended"}

var audioRates = []float64{32, 44.1, 48, 88.2, 96, 176.4, 192}

// LumMax : luminance maximale codée (CTA-861.3) en cd/m².
func LumMax(cv int) float64 { return 50 * math.Pow(2, float64(cv)/32) }

func (e *EDID) parseCTA(b []byte) {
	c := &CTA{Revision: int(b[1])}
	d := int(b[2])
	if c.Revision >= 2 {
		c.Underscan, c.BasicAudio, c.YCbCr444, c.YCbCr422 = b[3]&0x80 != 0, b[3]&0x40 != 0, b[3]&0x20 != 0, b[3]&0x10 != 0
		c.NativeDTDs = int(b[3] & 0x0F)
	}
	end := d
	if end == 0 || end > 127 {
		end = 4
	}
	for i := 4; i < end; {
		tag, l := int(b[i]>>5), int(b[i]&0x1F)
		if i+1+l > end {
			e.Problems = append(e.Problems, "cta-block-overflow")
			break
		}
		p := b[i+1 : i+1+l]
		switch tag {
		case 1: // audio
			for j := 0; j+2 < len(p); j += 3 {
				fmtCode := int(p[j]>>3) & 0x0F
				s := SAD{Format: audioFormats[fmtCode], Channels: int(p[j]&7) + 1}
				for k, r := range audioRates {
					if p[j+1]&(1<<uint(k)) != 0 {
						s.RatesKHz = append(s.RatesKHz, r)
					}
				}
				c.Audio = append(c.Audio, s)
			}
		case 2: // vidéo
			for _, svd := range p {
				vic, native := int(svd), false
				if svd >= 129 && svd <= 192 {
					vic, native = int(svd&0x7F), true
				}
				if vic == 0 || vic == 128 || vic == 254 || vic == 255 {
					continue
				}
				c.VICs = append(c.VICs, vic)
				if m, ok := VIC(vic); ok {
					m.Native = native
					e.Timings = append(e.Timings, m)
				}
			}
		case 3: // spécifique constructeur
			if len(p) < 3 {
				break
			}
			oui := fmt.Sprintf("%02X-%02X-%02X", p[2], p[1], p[0])
			c.VendorOUIs = append(c.VendorOUIs, oui)
			switch oui {
			case "00-0C-03":
				h := &HDMI{}
				if len(p) >= 5 {
					h.PhysicalAddress = fmt.Sprintf("%x.%x.%x.%x", p[3]>>4, p[3]&0xF, p[4]>>4, p[4]&0xF)
				}
				if len(p) >= 6 {
					h.DeepColor48, h.DeepColor36, h.DeepColor30 = p[5]&0x40 != 0, p[5]&0x20 != 0, p[5]&0x10 != 0
				}
				if len(p) >= 7 {
					h.MaxTMDSMHz = int(p[6]) * 5
				}
				c.HDMI = h
			case "C4-5D-D8":
				hf := &HDMIForum{}
				if len(p) >= 5 {
					hf.Version = int(p[3])
					hf.MaxTMDSRateMHz = int(p[4]) * 5
				}
				if len(p) >= 6 {
					hf.SCDC = p[5]&0x80 != 0
				}
				if len(p) >= 7 {
					hf.MaxFRLGbps = map[byte]int{1: 9, 2: 18, 3: 24, 4: 32, 5: 40, 6: 48}[p[6]>>4]
				}
				c.HDMIForum = hf
			}
		case 7: // étendu
			if len(p) < 1 {
				break
			}
			switch p[0] {
			case 5: // colorimétrie
				names := []string{"xvYCC601", "xvYCC709", "sYCC601", "opYCC601", "opRGB", "BT2020cYCC", "BT2020YCC", "BT2020RGB"}
				if len(p) >= 2 {
					for k, n := range names {
						if p[1]&(1<<uint(k)) != 0 {
							c.Colorimetry = append(c.Colorimetry, n)
						}
					}
				}
				if len(p) >= 3 && p[2]&0x80 != 0 {
					c.Colorimetry = append(c.Colorimetry, "DCI-P3")
				}
			case 6: // HDR statique
				h := &HDR{}
				if len(p) >= 2 {
					for k, n := range []string{"sdr", "hdr-traditional", "pq", "hlg"} {
						if p[1]&(1<<uint(k)) != 0 {
							h.EOTFs = append(h.EOTFs, n)
						}
					}
				}
				if len(p) >= 4 && p[3] != 0 {
					h.MaxLumCode, h.MaxLum = int(p[3]), round3(LumMax(int(p[3])))
				}
				if len(p) >= 5 && p[4] != 0 {
					h.MaxFALLCode, h.MaxFALL = int(p[4]), round3(LumMax(int(p[4])))
				}
				if len(p) >= 6 && p[5] != 0 && h.MaxLumCode != 0 {
					h.MinLumCode = int(p[5])
					h.MinLum = round3(LumMax(h.MaxLumCode) * math.Pow(float64(p[5])/255, 2) / 100)
				}
				c.HDR = h
			case 14: // YCbCr 4:2:0 uniquement
				for _, svd := range p[1:] {
					vic := int(svd)
					if svd >= 129 && svd <= 192 {
						vic = int(svd & 0x7F)
					}
					c.Y420VICs = append(c.Y420VICs, vic)
					if m, ok := VIC(vic); ok {
						e.Timings = append(e.Timings, m)
					}
				}
			}
		}
		i += 1 + l
	}
	if d >= 4 && d < 127 {
		for o := d; o+18 <= 127; o += 18 {
			if binary.LittleEndian.Uint16(b[o:]) == 0 {
				break
			}
			if t, ok := DTD(b[o:o+18], "cta-dtd"); ok {
				e.Timings = append(e.Timings, t)
			}
		}
	}
	if e.CTA == nil {
		e.CTA = c
	} else {
		// Plusieurs blocs CTA : fusion des listes.
		e.CTA.VICs = append(e.CTA.VICs, c.VICs...)
		e.CTA.Audio = append(e.CTA.Audio, c.Audio...)
		if c.HDR != nil {
			e.CTA.HDR = c.HDR
		}
		if c.HDMI != nil {
			e.CTA.HDMI = c.HDMI
		}
		if c.HDMIForum != nil {
			e.CTA.HDMIForum = c.HDMIForum
		}
		e.CTA.Colorimetry = append(e.CTA.Colorimetry, c.Colorimetry...)
		e.CTA.VendorOUIs = append(e.CTA.VendorOUIs, c.VendorOUIs...)
	}
}

func round3(f float64) float64 { return math.Round(f*1000) / 1000 }
