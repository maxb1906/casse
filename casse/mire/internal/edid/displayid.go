package edid

import (
	"fmt"
	"math"
)

func (e *EDID) parseDisplayID(b []byte) {
	// Bloc d'extension EDID : 0x70 puis section DisplayID.
	if len(b) < 6 {
		return
	}
	s := b[1:]
	ver, length := s[0], int(s[1])
	d := DisplayID{Version: fmt.Sprintf("%d.%d", ver>>4, ver&0xF), ProductType: int(s[2])}
	end := 4 + length
	if end > len(s)-1 {
		end = len(s) - 1
	}
	v2 := ver >= 0x20
	for i := 4; i+3 <= end; {
		tag, l := s[i], int(s[i+2])
		if tag == 0 && l == 0 && !v2 {
			break
		}
		if i+3+l > end {
			break
		}
		p := s[i+3 : i+3+l]
		switch {
		case tag == 0x03 || tag == 0x22: // timings détaillés type I (1.x) / VII (2.0)
			unitKHz := 10
			if tag == 0x22 {
				unitKHz = 1
			}
			for j := 0; j+20 <= len(p); j += 20 {
				t := p[j : j+20]
				clk := (int(t[0]) | int(t[1])<<8 | int(t[2])<<16) + 1
				ha := int(t[4]) | int(t[5])<<8 + 1
				hb := int(t[6]) | int(t[7])<<8 + 1
				va := int(t[12]) | int(t[13])<<8 + 1
				vb := int(t[14]) | int(t[15])<<8 + 1
				tm := Timing{HActive: ha, VActive: va, PixelClockK: clk * unitKHz, HTotal: ha + hb, VTotal: va + vb, Source: "displayid",
					Preferred: t[3]&0x80 != 0, Interlaced: t[3]&0x10 != 0}
				if tm.HTotal > 0 && tm.VTotal > 0 {
					tm.Refresh = math.Round(float64(tm.PixelClockK)*1000/float64(tm.HTotal*tm.VTotal)*1000) / 1000
				}
				e.Timings = append(e.Timings, tm)
			}
		case tag == 0x12 || tag == 0x28: // topologie en tuiles
			if len(p) >= 3 {
				d.Tiled = true
				d.TilesH = int(p[1]>>4) + 1 + int(p[3]>>6&3)<<4
				d.TilesV = int(p[1]&0xF) + 1 + int(p[3]>>4&3)<<4
			}
		}
		i += 3 + l
	}
	e.DisplayID = append(e.DisplayID, d)
}
