// Package usbids résout les identifiants USB (VID/PID, classes) à partir de
// la base usb.ids de linux-usb.org, embarquée compressée et datée.
//
// Licence de la base : double GPL-2.0-or-later / BSD-3-Clause ; la branche
// BSD-3-Clause est retenue (voir THIRD_PARTY_LICENSES.md).
package usbids

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strconv"
	"strings"
	"sync"
)

//go:embed data/usb.ids.gz
var dbGz []byte

// DB est la base chargée.
type DB struct {
	Version    string
	vendors    map[uint16]string
	products   map[uint32]string // vid<<16 | pid
	classes    map[uint8]string
	subclasses map[uint16]string // class<<8 | sub
	protocols  map[uint32]string // class<<16 | sub<<8 | proto
}

var (
	once sync.Once
	db   *DB
)

// Load renvoie la base embarquée (chargée une seule fois).
func Load() *DB {
	once.Do(func() { db = parse(dbGz) })
	return db
}

func hex16(s string) (uint16, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 16, 16)
	return uint16(v), err == nil
}

func parse(gz []byte) *DB {
	d := &DB{vendors: map[uint16]string{}, products: map[uint32]string{}, classes: map[uint8]string{},
		subclasses: map[uint16]string{}, protocols: map[uint32]string{}}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return d
	}
	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	var curVendor uint16
	var curClass, curSub uint8
	mode := "" // vendor, class, other
	first := true
	for sc.Scan() {
		l := sc.Text()
		if first {
			first = false
			if strings.HasPrefix(l, "# ") {
				d.Version = strings.TrimPrefix(l, "# ")
				continue
			}
		}
		switch {
		case strings.HasPrefix(l, "\t\t"):
			if mode == "class" {
				code, name, ok := strings.Cut(strings.TrimPrefix(l, "\t\t"), "  ")
				if v, ok2 := hex16(code); ok && ok2 {
					d.protocols[uint32(curClass)<<16|uint32(curSub)<<8|uint32(v)] = strings.TrimSpace(name)
				}
			}
		case strings.HasPrefix(l, "\t"):
			code, name, ok := strings.Cut(strings.TrimPrefix(l, "\t"), "  ")
			v, ok2 := hex16(code)
			if !ok || !ok2 {
				continue
			}
			switch mode {
			case "vendor":
				d.products[uint32(curVendor)<<16|uint32(v)] = strings.TrimSpace(name)
			case "class":
				curSub = uint8(v)
				d.subclasses[uint16(curClass)<<8|uint16(v)] = strings.TrimSpace(name)
			}
		case strings.HasPrefix(l, "C "):
			code, name, _ := strings.Cut(strings.TrimPrefix(l, "C "), "  ")
			if v, ok := hex16(code); ok {
				curClass, mode = uint8(v), "class"
				d.classes[curClass] = strings.TrimSpace(name)
			}
		default:
			code, name, ok := strings.Cut(l, "  ")
			if v, ok2 := hex16(code); ok && ok2 && len(code) == 4 {
				curVendor, mode = v, "vendor"
				d.vendors[v] = strings.TrimSpace(name)
			} else {
				mode = "other" // AT, HID, R, BIAS, PHY, HUT, L, HCC, VT…
			}
		}
	}
	return d
}

// Vendor renvoie le nom du fabricant.
func (d *DB) Vendor(vid uint16) string { return d.vendors[vid] }

// Product renvoie le nom du produit.
func (d *DB) Product(vid, pid uint16) string { return d.products[uint32(vid)<<16|uint32(pid)] }

// Class renvoie le nom de la classe, sous-classe et protocole.
func (d *DB) Class(class, sub, proto uint8) string {
	parts := []string{}
	if c := d.classes[class]; c != "" {
		parts = append(parts, c)
	}
	if s := d.subclasses[uint16(class)<<8|uint16(sub)]; s != "" && sub != 0 {
		parts = append(parts, s)
	}
	if p := d.protocols[uint32(class)<<16|uint32(sub)<<8|uint32(proto)]; p != "" && proto != 0 {
		parts = append(parts, p)
	}
	return strings.Join(parts, " / ")
}

// Counts renvoie le nombre de fabricants et produits (diagnostic).
func (d *DB) Counts() (int, int) { return len(d.vendors), len(d.products) }
