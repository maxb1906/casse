//go:build linux

package serial

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type unixPort struct {
	f        *os.File
	fd       int
	cfg      Config
	mu       sync.Mutex
	dtr, rts bool
}

// List renvoie les ports série du système (tests, banc Linux).
func List() ([]string, error) {
	var out []string
	for _, pat := range []string{"/dev/ttyS*", "/dev/ttyUSB*", "/dev/ttyACM*"} {
		m, _ := filepath.Glob(pat)
		out = append(out, m...)
	}
	return out, nil
}

var bauds = map[int]uint32{50: unix.B50, 75: unix.B75, 110: unix.B110, 134: unix.B134, 150: unix.B150, 200: unix.B200, 300: unix.B300,
	600: unix.B600, 1200: unix.B1200, 1800: unix.B1800, 2400: unix.B2400, 4800: unix.B4800, 9600: unix.B9600, 19200: unix.B19200,
	38400: unix.B38400, 57600: unix.B57600, 115200: unix.B115200, 230400: unix.B230400, 460800: unix.B460800, 921600: unix.B921600}

// Open ouvre un port (ou l'esclave d'une paire pty).
func Open(c Config) (Port, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	fd, err := unix.Open(c.Port, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	p := &unixPort{f: os.NewFile(uintptr(fd), c.Port), fd: fd, dtr: true, rts: true}
	if err := p.Reconfigure(c); err != nil {
		_ = p.f.Close()
		return nil, err
	}
	return p, nil
}

func (p *unixPort) Reconfigure(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b, ok := bauds[c.Baud]
	if !ok {
		return errors.New("débit non standard non pris en charge sous Linux")
	}
	t, err := unix.IoctlGetTermios(p.fd, unix.TCGETS)
	if err != nil {
		return err
	}
	t.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON | unix.IXOFF
	t.Oflag &^= unix.OPOST
	t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	t.Cflag &^= unix.CSIZE | unix.PARENB | unix.PARODD | unix.CSTOPB | unix.CRTSCTS | unix.CBAUD
	t.Cflag |= map[int]uint32{5: unix.CS5, 6: unix.CS6, 7: unix.CS7, 8: unix.CS8}[c.DataBits] | unix.CREAD | unix.CLOCAL | b
	switch c.Parity {
	case "E":
		t.Cflag |= unix.PARENB
	case "O":
		t.Cflag |= unix.PARENB | unix.PARODD
	}
	if c.StopBits == 2 {
		t.Cflag |= unix.CSTOPB
	}
	switch c.Flow {
	case "rtscts":
		t.Cflag |= unix.CRTSCTS
	case "xonxoff":
		t.Iflag |= unix.IXON | unix.IXOFF
	}
	t.Ispeed, t.Ospeed = b, b
	ds := c.ReadTimeout / (100 * time.Millisecond)
	if ds < 1 {
		ds = 1
	}
	t.Cc[unix.VMIN], t.Cc[unix.VTIME] = 0, uint8(ds)
	if err := unix.IoctlSetTermios(p.fd, unix.TCSETS, t); err != nil {
		return err
	}
	p.cfg = c
	return nil
}

func (p *unixPort) Read(b []byte) (int, error) {
	n, err := unix.Read(p.fd, b)
	if n < 0 {
		n = 0
	}
	return n, err
}

func (p *unixPort) Write(b []byte) (int, error) { return unix.Write(p.fd, b) }
func (p *unixPort) Close() error                { return p.f.Close() }

func (p *unixPort) modem(bit int, on bool) error {
	req := uint(unix.TIOCMBIC)
	if on {
		req = unix.TIOCMBIS
	}
	v := bit
	return unix.IoctlSetPointerInt(p.fd, req, v)
}

func (p *unixPort) SetDTR(on bool) error {
	p.mu.Lock()
	p.dtr = on
	p.mu.Unlock()
	return p.modem(unix.TIOCM_DTR, on)
}

func (p *unixPort) SetRTS(on bool) error {
	p.mu.Lock()
	p.rts = on
	p.mu.Unlock()
	return p.modem(unix.TIOCM_RTS, on)
}

func (p *unixPort) Lines() (Lines, error) {
	p.mu.Lock()
	l := Lines{DTR: p.dtr, RTS: p.rts}
	p.mu.Unlock()
	v, err := unix.IoctlGetInt(p.fd, unix.TIOCMGET)
	if err != nil {
		return l, nil //nolint:nilerr // pty : lignes d'entrée non disponibles, l'état connu (DTR/RTS) reste valable
	}
	l.Known = true
	l.CTS, l.DSR, l.RI, l.DCD = v&unix.TIOCM_CTS != 0, v&unix.TIOCM_DSR != 0, v&unix.TIOCM_RI != 0, v&unix.TIOCM_CD != 0
	return l, nil
}

func (p *unixPort) Flush() error   { return unix.IoctlSetInt(p.fd, unix.TCFLSH, unix.TCIOFLUSH) }
func (p *unixPort) Config() Config { return p.cfg }
