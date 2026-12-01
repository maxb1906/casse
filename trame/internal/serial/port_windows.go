//go:build windows

package serial

import (
	"errors"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	setRTS, clrRTS, setDTR, clrDTR = 3, 4, 5, 6
	msCTS, msDSR, msRING, msRLSD   = 0x10, 0x20, 0x40, 0x80
	purgeAll                       = 0x0001 | 0x0002 | 0x0004 | 0x0008
	fBinary, fParity               = 1 << 0, 1 << 1
	fOutxCts, fOutxDsr             = 1 << 2, 1 << 3
	fDtrEnable, fDtrHandshake      = 1 << 4, 2 << 4
	fOutX, fInX                    = 1 << 8, 1 << 9
	fRtsEnable, fRtsHandshake      = 1 << 12, 2 << 12
)

type winPort struct {
	h        windows.Handle
	cfg      Config
	mu       sync.Mutex
	dtr, rts bool
}

// List renvoie les ports COM présents (HARDWARE\DEVICEMAP\SERIALCOMM).
func List() ([]string, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer k.Close()
	names, err := k.ReadValueNames(0)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		if v, _, err := k.GetStringValue(n); err == nil {
			out = append(out, v)
		}
	}
	sortPorts(out)
	return out, nil
}

// Open ouvre un port.
func Open(c Config) (Port, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	name := c.Port
	if !strings.HasPrefix(name, `\\.\`) {
		name = `\\.\` + name
	}
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	wp := &winPort{h: h, dtr: true, rts: true}
	if err := wp.Reconfigure(c); err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return wp, nil
}

func (p *winPort) Reconfigure(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	var dcb windows.DCB
	if err := windows.GetCommState(p.h, &dcb); err != nil {
		return err
	}
	dcb.BaudRate = uint32(c.Baud)
	dcb.ByteSize = uint8(c.DataBits)
	dcb.Parity = map[string]uint8{"N": 0, "O": 1, "E": 2, "M": 3, "S": 4}[c.Parity]
	dcb.StopBits = map[float64]uint8{1: 0, 1.5: 1, 2: 2}[c.StopBits]
	flags := uint32(fBinary)
	if c.Parity != "N" {
		flags |= fParity
	}
	switch c.Flow {
	case "rtscts":
		flags |= fOutxCts | fRtsHandshake | fDtrEnable
	case "dtrdsr":
		flags |= fOutxDsr | fDtrHandshake | fRtsEnable
	case "xonxoff":
		flags |= fOutX | fInX | fDtrEnable | fRtsEnable
		dcb.XonChar, dcb.XoffChar, dcb.XonLim, dcb.XoffLim = 0x11, 0x13, 2048, 512
	default:
		flags |= fDtrEnable | fRtsEnable
	}
	dcb.Flags = flags
	dcb.DCBlength = uint32(28)
	if err := windows.SetCommState(p.h, &dcb); err != nil {
		return err
	}
	ms := uint32(c.ReadTimeout.Milliseconds())
	if ms == 0 {
		ms = 100
	}
	// Lecture : rend la main dès que des données sont là, ou après ms.
	t := windows.CommTimeouts{ReadIntervalTimeout: 0xFFFFFFFF, ReadTotalTimeoutMultiplier: 0xFFFFFFFF, ReadTotalTimeoutConstant: ms,
		WriteTotalTimeoutConstant: 2000}
	if err := windows.SetCommTimeouts(p.h, &t); err != nil {
		return err
	}
	p.cfg = c
	return nil
}

func (p *winPort) Read(b []byte) (int, error) {
	var n uint32
	err := windows.ReadFile(p.h, b, &n, nil)
	return int(n), err
}

func (p *winPort) Write(b []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(p.h, b, &n, nil)
	return int(n), err
}

func (p *winPort) Close() error { return windows.CloseHandle(p.h) }

func (p *winPort) SetDTR(on bool) error {
	f := uint32(clrDTR)
	if on {
		f = setDTR
	}
	p.mu.Lock()
	p.dtr = on
	p.mu.Unlock()
	return windows.EscapeCommFunction(p.h, f)
}

func (p *winPort) SetRTS(on bool) error {
	f := uint32(clrRTS)
	if on {
		f = setRTS
	}
	p.mu.Lock()
	p.rts = on
	p.mu.Unlock()
	return windows.EscapeCommFunction(p.h, f)
}

func (p *winPort) Lines() (Lines, error) {
	var st uint32
	if err := windows.GetCommModemStatus(p.h, &st); err != nil {
		return Lines{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return Lines{DTR: p.dtr, RTS: p.rts, CTS: st&msCTS != 0, DSR: st&msDSR != 0, RI: st&msRING != 0, DCD: st&msRLSD != 0, Known: true}, nil
}

func (p *winPort) Flush() error   { return windows.PurgeComm(p.h, purgeAll) }
func (p *winPort) Config() Config { return p.cfg }
