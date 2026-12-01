//go:build linux

package trame

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/maxb1906/casse/pkg/app"
	"github.com/maxb1906/casse/pkg/report"
	"github.com/maxb1906/casse/trame/internal/scanner"
)

func env(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", "")
}

func openPTY(t *testing.T) (*os.File, string) {
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	_ = unix.IoctlSetPointerInt(int(m.Fd()), unix.TIOCSPTLCK, 0)
	n, _ := unix.IoctlGetInt(int(m.Fd()), unix.TIOCGPTN)
	tm, _ := unix.IoctlGetTermios(int(m.Fd()), unix.TCGETS)
	tm.Lflag &^= unix.ECHO | unix.ICANON
	tm.Oflag &^= unix.OPOST
	_ = unix.IoctlSetTermios(int(m.Fd()), unix.TCSETS, tm)
	t.Cleanup(func() { _ = m.Close() })
	return m, "/dev/pts/" + strings.TrimSpace(strings.Repeat(" ", 0)+itoa(n))
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func TestCLISerialSICS(t *testing.T) {
	env(t)
	m, slave := openPTY(t)
	// Balance simulée : répond à SI par une pesée.
	go func() {
		buf := make([]byte, 64)
		for {
			_ = m.SetReadDeadline(time.Now().Add(2 * time.Second))
			n, err := m.Read(buf)
			if err != nil {
				return
			}
			if strings.Contains(string(buf[:n]), "SI") {
				_, _ = m.Write([]byte("S S      0.735 kg\r\n"))
			}
		}
	}()
	var out, errb bytes.Buffer
	code := app.RunCLI(Tool(), []string{"serial", slave, "--profile", "sics", "--duration", "700ms", "--hex", "--lang", "fr"}, nil, &out, &errb)
	if code != report.ExitOK {
		t.Fatalf("%d %s", code, errb.String())
	}
	s := out.String()
	if !strings.Contains(s, "TX 53 49 0D 0A") || !strings.Contains(s, "0.735 kg (stable)") {
		t.Fatalf("sortie:\n%s", s)
	}
	// Profil en lecture seule : envoi refusé.
	if c := app.RunCLI(Tool(), []string{"serial", slave, "--profile", "payment", "--send", "X", "--duration", "100ms"}, nil, &out, &errb); c != report.ExitError {
		t.Fatal("envoi vers un terminal de paiement accepté", c)
	}
}

func TestCLILoopback(t *testing.T) {
	env(t)
	m, slave := openPTY(t)
	go func() {
		buf := make([]byte, 1024)
		for {
			_ = m.SetReadDeadline(time.Now().Add(3 * time.Second))
			n, err := m.Read(buf)
			if err != nil {
				return
			}
			_, _ = m.Write(buf[:n])
		}
	}()
	var out, errb bytes.Buffer
	if code := app.RunCLI(Tool(), []string{"loopback", slave}, nil, &out, &errb); code != report.ExitOK {
		t.Fatalf("%d %s %s", code, out.String(), errb.String())
	}
}

func TestScannerBridge(t *testing.T) {
	env(t)
	b := app.NewBridge(Tool(), nil, nil)
	t.Cleanup(func() { _ = b.Close() })
	recv := scanner.Simulate(scanner.DefaultReference, scanner.Layouts["us"], scanner.Layouts["be"], false)
	args, _ := json.Marshal(map[string]string{"reference": scanner.DefaultReference, "received": recv + "\r"})
	res, err := b.CallJSON(context.Background(), "scanner.analyze", string(args))
	if err != nil || !strings.Contains(res, "trame.scan.layout") {
		t.Fatal(res, err)
	}
	ref, err := b.CallJSON(context.Background(), "scanner.reference", "")
	if err != nil || !strings.Contains(ref, "<svg") {
		t.Fatal(err)
	}
	if out := Unescape(`SI\r\n\x02`); string(out) != "SI\r\n\x02" {
		t.Fatalf("%q", out)
	}
}

func TestUnixReports(t *testing.T) {
	env(t)
	var out, errb bytes.Buffer
	// Hors Windows : rapport produit avec limite explicite, pas d'erreur.
	if code := app.RunCLI(Tool(), []string{"usb", "--lang", "en"}, nil, &out, &errb); code > report.ExitWarnings {
		t.Fatalf("%d %s", code, errb.String())
	}
}
