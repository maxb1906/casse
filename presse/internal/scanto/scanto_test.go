package scanto

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func netbios(payload []byte) []byte {
	h := []byte{0, byte(len(payload) >> 16), byte(len(payload) >> 8), byte(len(payload))}
	return append(h, payload...)
}

func readNetbios(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	b := make([]byte, int(h[1])<<16|int(h[2])<<8|int(h[3]))
	_, err := io.ReadFull(r, b)
	return b, err
}

// fakeSMB répond en SMB2 (dialecte donné) et, si smb1, accepte NT LM 0.12.
func fakeSMB(t *testing.T, dialect uint16, smb1, signing bool) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				req, err := readNetbios(c)
				if err != nil {
					return
				}
				switch req[0] {
				case 0xfe:
					resp := make([]byte, 64+65)
					copy(resp, []byte{0xfe, 'S', 'M', 'B'})
					binary.LittleEndian.PutUint16(resp[4:], 64)
					binary.LittleEndian.PutUint16(resp[64:], 65)
					sec := uint16(1)
					if signing {
						sec |= 2
					}
					binary.LittleEndian.PutUint16(resp[66:], sec)
					binary.LittleEndian.PutUint16(resp[68:], dialect)
					_, _ = c.Write(netbios(resp))
				case 0xff:
					if !smb1 {
						return // fermeture : SMBv1 désactivé
					}
					resp := make([]byte, 37+34)
					copy(resp, []byte{0xff, 'S', 'M', 'B', 0x72})
					resp[32] = 17
					_, _ = c.Write(netbios(resp))
				}
			}(c)
		}
	}()
	return ln.Addr().String()
}

func TestSMB(t *testing.T) {
	addr := fakeSMB(t, 0x0311, false, true)
	h, p, _ := net.SplitHostPort(addr)
	port := 0
	for _, c := range p {
		port = port*10 + int(c-'0')
	}
	i := ProbeSMB(context.Background(), h, port, time.Second)
	if !i.Reachable || i.SMB1 || i.MaxDialect != "3.1.1" || !i.SigningRequired {
		t.Fatalf("%+v", i)
	}
	addr = fakeSMB(t, 0x0210, true, false)
	_, p, _ = net.SplitHostPort(addr)
	port = 0
	for _, c := range p {
		port = port*10 + int(c-'0')
	}
	i = ProbeSMB(context.Background(), h, port, time.Second)
	if !i.SMB1 || i.MaxDialect != "2.1" {
		t.Fatalf("%+v", i)
	}
	if i := ProbeSMB(context.Background(), "127.0.0.1", 1, 300*time.Millisecond); i.Reachable || i.Error == "" {
		t.Fatalf("%+v", i)
	}
}

func TestSMTP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		w := bufio.NewWriter(c)
		r := bufio.NewReader(c)
		w.WriteString("220 relais.hopital.local ESMTP\r\n")
		w.Flush()
		for {
			l, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(l, "EHLO"):
				w.WriteString("250-relais.hopital.local\r\n250-SIZE 10240000\r\n250 AUTH LOGIN PLAIN\r\n")
			case strings.HasPrefix(l, "QUIT"):
				w.WriteString("221 bye\r\n")
				w.Flush()
				return
			default:
				w.WriteString("502 no\r\n")
			}
			w.Flush()
		}
	}()
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	port := 0
	for _, c := range p {
		port = port*10 + int(c-'0')
	}
	i := ProbeSMTP(context.Background(), h, port, time.Second, nil)
	if !i.Reachable || i.STARTTLS || len(i.AuthMethods) != 2 || i.Error != "" {
		t.Fatalf("%+v", i)
	}
}
