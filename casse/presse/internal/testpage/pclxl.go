package testpage

import (
	"encoding/binary"
	"math"
)

// Générateur PCL XL 2.0 minimal (HP PCL XL Feature Reference), ordre des
// octets « petit-boutiste » (en-tête « ) »).
type xl struct{ b []byte }

const (
	xlUbyte      = 0xc0
	xlUint16     = 0xc1
	xlReal32     = 0xc5
	xlUbyteArray = 0xc8
	xlUint16XY   = 0xd1
	xlSint16XY   = 0xd3
	xlAttr       = 0xf8
)

// Opérateurs.
const (
	opBeginSession    = 0x41
	opEndSession      = 0x42
	opBeginPage       = 0x43
	opEndPage         = 0x44
	opOpenDataSource  = 0x48
	opCloseDataSource = 0x49
	opSetBrushSource  = 0x63
	opSetColorSpace   = 0x6a
	opSetCursor       = 0x6b
	opSetFont         = 0x6f
	opText            = 0xa8
)

// Attributs.
const (
	atColorSpace      = 0x03
	atGrayLevel       = 0x09
	atMediaSize       = 0x25
	atOrientation     = 0x28
	atPageCopies      = 0x31
	atPoint           = 0x4c
	atDataOrg         = 0x82
	atMeasure         = 0x86
	atSourceType      = 0x88
	atUnitsPerMeasure = 0x89
	atErrorReport     = 0x8f
	atCharSize        = 0xa2
	atFontName        = 0xa8
	atSymbolSet       = 0xa9
	atTextData        = 0xab
)

func (x *xl) ubyte(v byte, attr byte) { x.b = append(x.b, xlUbyte, v, xlAttr, attr) }
func (x *xl) uint16(v uint16, attr byte) {
	x.b = append(x.b, xlUint16)
	x.b = binary.LittleEndian.AppendUint16(x.b, v)
	x.b = append(x.b, xlAttr, attr)
}
func (x *xl) uint16xy(a, b uint16, attr byte) {
	x.b = append(x.b, xlUint16XY)
	x.b = binary.LittleEndian.AppendUint16(x.b, a)
	x.b = binary.LittleEndian.AppendUint16(x.b, b)
	x.b = append(x.b, xlAttr, attr)
}
func (x *xl) sint16xy(a, b int16, attr byte) {
	x.b = append(x.b, xlSint16XY)
	x.b = binary.LittleEndian.AppendUint16(x.b, uint16(a))
	x.b = binary.LittleEndian.AppendUint16(x.b, uint16(b))
	x.b = append(x.b, xlAttr, attr)
}
func (x *xl) real32(v float32, attr byte) {
	x.b = append(x.b, xlReal32)
	x.b = binary.LittleEndian.AppendUint32(x.b, math.Float32bits(v))
	x.b = append(x.b, xlAttr, attr)
}
func (x *xl) array(v []byte, attr byte) {
	x.b = append(x.b, xlUbyteArray, xlUint16)
	x.b = binary.LittleEndian.AppendUint16(x.b, uint16(len(v)))
	x.b = append(x.b, v...)
	x.b = append(x.b, xlAttr, attr)
}
func (x *xl) op(o byte) { x.b = append(x.b, o) }

func pclxl(in Info) []byte {
	x := &xl{b: []byte(") HP-PCL XL;2;0;Comment Presse page de diagnostic\n")}
	x.ubyte(0, atMeasure) // eInch
	x.uint16xy(600, 600, atUnitsPerMeasure)
	x.ubyte(3, atErrorReport) // eBackChAndErrPage
	x.op(opBeginSession)
	x.ubyte(0, atSourceType) // eDefaultDataSource
	x.ubyte(1, atDataOrg)    // eBinaryLowByteFirst
	x.op(opOpenDataSource)
	x.ubyte(0, atOrientation) // portrait
	x.ubyte(2, atMediaSize)   // eA4Paper
	x.op(opBeginPage)
	x.ubyte(1, atColorSpace) // eGray
	x.op(opSetColorSpace)
	x.ubyte(0, atGrayLevel)
	x.op(opSetBrushSource)
	font := []byte("Courier         ") // 16 caractères
	y := int16(300)
	for i, l := range in.lines(PCLXL) {
		size := float32(40)
		if i == 0 {
			size = 70
		}
		x.array(font, atFontName)
		x.real32(size, atCharSize)
		x.uint16(629, atSymbolSet) // Windows Latin 1 (19U = 629)
		x.op(opSetFont)
		x.sint16xy(300, y, atPoint)
		x.op(opSetCursor)
		s := ascii(l)
		if s == "" {
			s = " "
		}
		x.array([]byte(s), atTextData)
		x.op(opText)
		y += 100
	}
	// Motif de grille textuel.
	for i := 0; i < 6; i++ {
		x.sint16xy(300, y+int16(i*90), atPoint)
		x.op(opSetCursor)
		x.array([]byte("+---------+---------+---------+---------+---------+"), atTextData)
		x.op(opText)
	}
	x.uint16(1, atPageCopies)
	x.op(opEndPage)
	x.op(opCloseDataSource)
	x.op(opEndSession)
	return x.b
}
