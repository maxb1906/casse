//go:build linux

package serial

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// openPTY crée une paire pty : le maître simule l'équipement (comme une
// paire com0com sous Windows), l'esclave est ouvert comme port série.
func openPTY(t *testing.T) (*os.File, string) {
	t.Helper()
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skip("pty indisponible:", err)
	}
	if err := unix.IoctlSetPointerInt(int(m.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	// Maître en mode brut.
	tm, _ := unix.IoctlGetTermios(int(m.Fd()), unix.TCGETS)
	tm.Lflag &^= unix.ECHO | unix.ICANON
	tm.Oflag &^= unix.OPOST
	_ = unix.IoctlSetTermios(int(m.Fd()), unix.TCSETS, tm)
	t.Cleanup(func() { _ = m.Close() })
	return m, "/dev/pts/" + itoa(n)
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func TestOpenSendReceive(t *testing.T) {
	m, slave := openPTY(t)
	c := Default(slave)
	p, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var got []Chunk
	ch := make(chan Chunk, 10)
	s := &Session{Port: p, OnData: func(c Chunk) { ch <- c }}
	s.Start(context.Background())
	rec := filepath.Join(t.TempDir(), "session.txt")
	if err := s.Record(rec); err != nil {
		t.Fatal(err)
	}
	// L'« équipement » envoie une pesée SICS.
	_, _ = m.Write([]byte("S S     12.345 kg\r\n"))
	deadline := time.After(2 * time.Second)
	for len(got) == 0 || !strings.Contains(got[len(got)-1].Text, "<LF>") {
		select {
		case c := <-ch:
			if c.Dir == "rx" {
				got = append(got, c)
			}
		case <-deadline:
			t.Fatalf("rien reçu: %+v", got)
		}
	}
	var all string
	for _, c := range got {
		all += string(c.Data)
	}
	w, ok := ParseSICS(all)
	if !ok || !w.Stable || w.Value != "12.345" || w.Unit != "kg" {
		t.Fatalf("%+v", w)
	}
	if err := s.Send([]byte("SI\r\n")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	_ = m.SetReadDeadline(time.Now().Add(time.Second))
	n, _ := m.Read(buf)
	if string(buf[:n]) != "SI\r\n" {
		t.Fatalf("émission %q", buf[:n])
	}
	s.Stop()
	b, _ := os.ReadFile(rec)
	if !strings.Contains(string(b), "RX") || !strings.Contains(string(b), "53 20 53") || !strings.Contains(string(b), "TX") {
		t.Fatalf("enregistrement:\n%s", b)
	}
	l, err := p.Lines()
	if err != nil || !l.DTR {
		t.Fatal(l, err)
	}
	if err := p.Reconfigure(Config{Port: slave, Baud: 19200, DataBits: 7, Parity: "E", StopBits: 2, Flow: "rtscts"}); err != nil {
		t.Fatal(err)
	}
}

func TestLoopbackAndDetect(t *testing.T) {
	m, slave := openPTY(t)
	p, err := Open(Default(slave))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	// Bouchon TX↔RX : le maître renvoie tout ce qu'il reçoit.
	stop := make(chan struct{})
	go func() {
		buf := make([]byte, 1024)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = m.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
			n, _ := m.Read(buf)
			if n > 0 {
				_, _ = m.Write(buf[:n])
			}
		}
	}()
	r, err := Loopback(p, 200, 2*time.Second)
	close(stop)
	if err != nil || !r.OK || r.Received != 200 {
		t.Fatalf("%+v %v", r, err)
	}
	// Détection : l'équipement émet en continu du texte lisible.
	go func() {
		for i := 0; i < 30; i++ {
			_, _ = m.Write([]byte("ST,GS,+0001.25 kg\r\n"))
			time.Sleep(20 * time.Millisecond)
		}
	}()
	best, all, err := DetectBaud(context.Background(), p, []int{9600}, nil, 300*time.Millisecond)
	if err != nil || best.Baud != 9600 || best.Printable < 0.99 || len(all) != 1 {
		t.Fatalf("%+v %v", best, err)
	}
}

func TestParsersAndScore(t *testing.T) {
	if w, ok := ParseSICS("S D      0.98 kg"); !ok || w.Stable || w.Status != "D" {
		t.Fatal(w)
	}
	if w, ok := ParseSICS("S +"); !ok || w.Status != "+" {
		t.Fatal(w)
	}
	if w, ok := ParseWeight("ST,GS,+0001.25 kg"); !ok || w.Value != "+0001.25" || w.Unit != "kg" {
		t.Fatal(w)
	}
	if p, _ := Score([]byte{0xff, 0x13, 0x87, 0x00, 0xfe, 0x9a}); p > 0.4 {
		t.Fatal("octets aléatoires jugés lisibles")
	}
	if Printable([]byte{0x02, 'A', 0x0d, 0x0a, 0x99}) != "<STX>A<CR><LF><99>" || HexDump([]byte{1, 0xab}) != "01 AB" {
		t.Fatal("rendu")
	}
	c := Config{Port: "COM3", Baud: 9600, Parity: "x"}
	if c.Validate() == nil {
		t.Fatal("parité invalide acceptée")
	}
	if _, ok := FindProfile("payment"); !ok {
		t.Fatal("profil")
	}
}
