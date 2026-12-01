// Package ipp implémente le codec IPP (RFC 8010/8011), un client minimal
// (Get-Printer-Attributes, Get-Jobs, Print-Job) et un serveur de banc de
// test pour remplacer ippeveprinter dans `go test`.
package ipp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// Étiquettes de groupe.
const (
	TagOperation   byte = 0x01
	TagJob         byte = 0x02
	TagEnd         byte = 0x03
	TagPrinter     byte = 0x04
	TagUnsupported byte = 0x05
)

// Étiquettes de valeur.
const (
	TagUnsupportedValue byte = 0x10
	TagUnknown          byte = 0x12
	TagNoValue          byte = 0x13
	TagInteger          byte = 0x21
	TagBoolean          byte = 0x22
	TagEnum             byte = 0x23
	TagOctetString      byte = 0x30
	TagDateTime         byte = 0x31
	TagResolution       byte = 0x32
	TagRange            byte = 0x33
	TagBegCollection    byte = 0x34
	TagTextLang         byte = 0x35
	TagNameLang         byte = 0x36
	TagEndCollection    byte = 0x37
	TagText             byte = 0x41
	TagName             byte = 0x42
	TagKeyword          byte = 0x44
	TagURI              byte = 0x45
	TagURIScheme        byte = 0x46
	TagCharset          byte = 0x47
	TagLanguage         byte = 0x48
	TagMimeType         byte = 0x49
	TagMemberName       byte = 0x4a
)

// Opérations.
const (
	OpPrintJob              uint16 = 0x0002
	OpValidateJob           uint16 = 0x0004
	OpGetJobs               uint16 = 0x000A
	OpGetPrinterAttributes  uint16 = 0x000B
	StatusOK                uint16 = 0x0000
	StatusClientBadRequest  uint16 = 0x0400
	StatusClientNotFound    uint16 = 0x0406
	StatusServerUnsupported uint16 = 0x0501
)

// Resolution est une valeur de résolution.
type Resolution struct {
	X, Y int32
	Unit int8 // 3 = dpi, 4 = dpcm
}

// Range est une plage d'entiers.
type Range struct{ Low, High int32 }

// Value est une valeur typée. V vaut int32, bool, string, []byte,
// time.Time, Resolution, Range ou []Attribute (collection).
type Value struct {
	Tag byte
	V   any
}

// Attribute est un attribut multivalué.
type Attribute struct {
	Name   string
	Values []Value
}

// Group est un groupe d'attributs.
type Group struct {
	Tag   byte
	Attrs []Attribute
}

// Message est une requête ou une réponse IPP.
type Message struct {
	Major, Minor byte
	Code         uint16 // opération (requête) ou statut (réponse)
	RequestID    uint32
	Groups       []Group
	Data         []byte // document éventuel
}

// Group renvoie le premier groupe de l'étiquette donnée.
func (m *Message) Group(tag byte) *Group {
	for i := range m.Groups {
		if m.Groups[i].Tag == tag {
			return &m.Groups[i]
		}
	}
	return nil
}

// Attr renvoie un attribut d'un groupe (nil si absent).
func (g *Group) Attr(name string) *Attribute {
	if g == nil {
		return nil
	}
	for i := range g.Attrs {
		if g.Attrs[i].Name == name {
			return &g.Attrs[i]
		}
	}
	return nil
}

// Add ajoute un attribut.
func (g *Group) Add(name string, tag byte, vals ...any) {
	a := Attribute{Name: name}
	for _, v := range vals {
		a.Values = append(a.Values, Value{Tag: tag, V: v})
	}
	g.Attrs = append(g.Attrs, a)
}

// Strings renvoie les valeurs textuelles.
func (a *Attribute) Strings() []string {
	if a == nil {
		return nil
	}
	var out []string
	for _, v := range a.Values {
		switch x := v.V.(type) {
		case string:
			out = append(out, x)
		case []byte:
			out = append(out, string(x))
		}
	}
	return out
}

// Ints renvoie les valeurs entières.
func (a *Attribute) Ints() []int {
	if a == nil {
		return nil
	}
	var out []int
	for _, v := range a.Values {
		if x, ok := v.V.(int32); ok {
			out = append(out, int(x))
		}
	}
	return out
}

// Encode sérialise le message.
func (m *Message) Encode() ([]byte, error) {
	var b bytes.Buffer
	maj, min := m.Major, m.Minor
	if maj == 0 {
		maj, min = 2, 0
	}
	b.Write([]byte{maj, min})
	_ = binary.Write(&b, binary.BigEndian, m.Code)
	_ = binary.Write(&b, binary.BigEndian, m.RequestID)
	for _, g := range m.Groups {
		b.WriteByte(g.Tag)
		for _, a := range g.Attrs {
			if err := writeAttr(&b, a.Name, a.Values); err != nil {
				return nil, err
			}
		}
	}
	b.WriteByte(TagEnd)
	b.Write(m.Data)
	return b.Bytes(), nil
}

func writeAttr(b *bytes.Buffer, name string, vals []Value) error {
	if len(vals) == 0 {
		vals = []Value{{Tag: TagNoValue}}
	}
	for i, v := range vals {
		n := name
		if i > 0 {
			n = ""
		}
		if err := writeValue(b, v.Tag, n, v); err != nil {
			return fmt.Errorf("%s : %w", name, err)
		}
	}
	return nil
}

func writeValue(b *bytes.Buffer, tag byte, name string, v Value) error {
	var data []byte
	switch tag {
	case TagBegCollection:
		writeHeader(b, tag, name, nil)
		members, _ := v.V.([]Attribute)
		for _, mem := range members {
			writeHeader(b, TagMemberName, "", []byte(mem.Name))
			for _, mv := range mem.Values {
				if err := writeValue(b, mv.Tag, "", mv); err != nil {
					return err
				}
			}
		}
		writeHeader(b, TagEndCollection, "", nil)
		return nil
	case TagInteger, TagEnum:
		x, ok := v.V.(int32)
		if !ok {
			if i, ok2 := v.V.(int); ok2 {
				x, ok = int32(i), true
			}
		}
		if !ok {
			return errors.New("entier attendu")
		}
		data = binary.BigEndian.AppendUint32(nil, uint32(x))
	case TagBoolean:
		if x, _ := v.V.(bool); x {
			data = []byte{1}
		} else {
			data = []byte{0}
		}
	case TagResolution:
		r, _ := v.V.(Resolution)
		data = binary.BigEndian.AppendUint32(nil, uint32(r.X))
		data = binary.BigEndian.AppendUint32(data, uint32(r.Y))
		data = append(data, byte(r.Unit))
	case TagRange:
		r, _ := v.V.(Range)
		data = binary.BigEndian.AppendUint32(nil, uint32(r.Low))
		data = binary.BigEndian.AppendUint32(data, uint32(r.High))
	case TagDateTime:
		t, _ := v.V.(time.Time)
		t = t.UTC()
		data = []byte{byte(t.Year() >> 8), byte(t.Year()), byte(t.Month()), byte(t.Day()), byte(t.Hour()), byte(t.Minute()), byte(t.Second()), 0, '+', 0, 0}
	case TagNoValue, TagUnknown, TagUnsupportedValue:
	default:
		switch x := v.V.(type) {
		case string:
			data = []byte(x)
		case []byte:
			data = x
		default:
			return fmt.Errorf("valeur %T pour l'étiquette 0x%02x", v.V, tag)
		}
	}
	writeHeader(b, tag, name, data)
	return nil
}

func writeHeader(b *bytes.Buffer, tag byte, name string, data []byte) {
	b.WriteByte(tag)
	_ = binary.Write(b, binary.BigEndian, uint16(len(name)))
	b.WriteString(name)
	_ = binary.Write(b, binary.BigEndian, uint16(len(data)))
	b.Write(data)
}

// Decode lit un message complet (les octets après le groupe de fin sont
// le document).
func Decode(r io.Reader) (*Message, error) {
	br := &reader{r: r}
	h := br.bytes(8)
	if br.err != nil {
		return nil, fmt.Errorf("en-tête IPP : %w", br.err)
	}
	m := &Message{Major: h[0], Minor: h[1], Code: binary.BigEndian.Uint16(h[2:]), RequestID: binary.BigEndian.Uint32(h[4:])}
	var cur *Group
	var last *Attribute
	for {
		tag := br.byte()
		if br.err != nil {
			return nil, fmt.Errorf("IPP tronqué : %w", br.err)
		}
		if tag == TagEnd {
			break
		}
		if tag < 0x10 {
			m.Groups = append(m.Groups, Group{Tag: tag})
			cur = &m.Groups[len(m.Groups)-1]
			last = nil
			continue
		}
		if cur == nil {
			return nil, errors.New("attribut hors groupe")
		}
		name, val, err := br.value(tag)
		if err != nil {
			return nil, err
		}
		if name == "" {
			if last == nil {
				return nil, errors.New("valeur additionnelle sans attribut")
			}
			last.Values = append(last.Values, val)
			continue
		}
		cur.Attrs = append(cur.Attrs, Attribute{Name: name, Values: []Value{val}})
		last = &cur.Attrs[len(cur.Attrs)-1]
	}
	rest, err := io.ReadAll(io.LimitReader(r, 256<<20))
	if err != nil {
		return nil, err
	}
	m.Data = rest
	return m, nil
}

type reader struct {
	r   io.Reader
	err error
}

func (r *reader) bytes(n int) []byte {
	if r.err != nil {
		return nil
	}
	b := make([]byte, n)
	_, r.err = io.ReadFull(r.r, b)
	return b
}

func (r *reader) byte() byte {
	b := r.bytes(1)
	if r.err != nil {
		return 0
	}
	return b[0]
}

func (r *reader) u16() int {
	b := r.bytes(2)
	if r.err != nil {
		return 0
	}
	return int(binary.BigEndian.Uint16(b))
}

func (r *reader) value(tag byte) (string, Value, error) {
	name := string(r.bytes(r.u16()))
	data := r.bytes(r.u16())
	if r.err != nil {
		return "", Value{}, r.err
	}
	v, err := r.decodeValue(tag, data)
	return name, v, err
}

func (r *reader) decodeValue(tag byte, data []byte) (Value, error) {
	v := Value{Tag: tag}
	switch tag {
	case TagInteger, TagEnum:
		if len(data) != 4 {
			return v, errors.New("entier IPP de taille invalide")
		}
		v.V = int32(binary.BigEndian.Uint32(data))
	case TagBoolean:
		v.V = len(data) > 0 && data[0] != 0
	case TagResolution:
		if len(data) != 9 {
			return v, errors.New("résolution invalide")
		}
		v.V = Resolution{int32(binary.BigEndian.Uint32(data)), int32(binary.BigEndian.Uint32(data[4:])), int8(data[8])}
	case TagRange:
		if len(data) != 8 {
			return v, errors.New("plage invalide")
		}
		v.V = Range{int32(binary.BigEndian.Uint32(data)), int32(binary.BigEndian.Uint32(data[4:]))}
	case TagDateTime:
		if len(data) == 11 {
			v.V = time.Date(int(data[0])<<8|int(data[1]), time.Month(data[2]), int(data[3]), int(data[4]), int(data[5]), int(data[6]), 0, time.UTC)
		}
	case TagBegCollection:
		members, err := r.collection()
		if err != nil {
			return v, err
		}
		v.V = members
	case TagOctetString:
		v.V = data
	case TagTextLang, TagNameLang:
		// langue (2 octets + texte) puis valeur
		if len(data) >= 2 {
			ln := int(binary.BigEndian.Uint16(data))
			if 2+ln+2 <= len(data) {
				v.V = string(data[4+ln:])
				break
			}
		}
		v.V = string(data)
	default:
		v.V = string(data)
	}
	return v, nil
}

func (r *reader) collection() ([]Attribute, error) {
	var out []Attribute
	for {
		tag := r.byte()
		if r.err != nil {
			return nil, r.err
		}
		_, data := r.bytes(r.u16()), r.bytes(r.u16())
		if r.err != nil {
			return nil, r.err
		}
		switch tag {
		case TagEndCollection:
			return out, nil
		case TagMemberName:
			out = append(out, Attribute{Name: string(data)})
		default:
			if len(out) == 0 {
				return nil, errors.New("valeur de collection sans nom de membre")
			}
			v, err := r.decodeValue(tag, data)
			if err != nil {
				return nil, err
			}
			out[len(out)-1].Values = append(out[len(out)-1].Values, v)
		}
	}
}
